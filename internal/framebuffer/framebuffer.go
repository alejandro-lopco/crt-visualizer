// Package framebuffer da acceso a la pantalla de la Pi. Con DRM/KMS, Abrir dibuja
// en ella y Lector copia lo que se ve. Consultar obtiene el formato de /dev/fb0,
// que es lo que lee el visor cuando se arranca sin sudo. Los métodos de Campo
// convierten colores entre esos formatos y RGB de 8 bits.
package framebuffer

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

// Dispositivo es el framebuffer de la salida de vídeo de la Pi.
const Dispositivo = "/dev/fb0"

// Números de las peticiones ioctl, definidos en <linux/fb.h>.
const (
	fbioGetVScreenInfo = 0x4600
	fbioGetFScreenInfo = 0x4602
)

// Campo es fb_bitfield: qué bits del píxel ocupa un color.
type Campo struct {
	Desplazamiento uint32
	Longitud       uint32
	MsbDerecha     uint32
}

// infoVariable es fb_var_screeninfo. El kernel escribe los 160 bytes de la
// estructura, así que hay que declararla entera aunque solo se use el principio.
type infoVariable struct {
	Ancho, Alto               uint32
	AnchoVirtual, AltoVirtual uint32
	DesplazX, DesplazY        uint32
	BitsPorPixel              uint32
	Grises                    uint32
	Rojo, Verde, Azul, Alfa   Campo
	_                         [20]uint32
}

// infoFija es fb_fix_screeninfo. Los unsigned long de C son uintptr: ambos
// miden 8 bytes en arm64, y Go añade los mismos huecos de alineación que C.
type infoFija struct {
	ID            [16]byte
	MemInicio     uintptr
	MemLongitud   uint32
	_             [3]uint32
	_             [3]uint16
	LongitudLinea uint32
	MmioInicio    uintptr
	_             [2]uint32
	_             [3]uint16
}

// Formato reúne lo necesario para interpretar los bytes de la pantalla.
type Formato struct {
	Ancho, Alto       int
	DesplazY          int // Primera línea visible de la memoria.
	BytesLinea        int
	BytesPixel        int
	Rojo, Verde, Azul Campo
}

func ioctl(f *os.File, peticion uintptr, destino unsafe.Pointer) error {
	for {
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), peticion, uintptr(destino))
		switch errno {
		case 0:
			return nil
		case syscall.EINTR:
			// Una señal ha interrumpido la llamada: se repite. Puede pasar en
			// cualquier momento, porque el runtime de Go envía señales a sus hilos.
		default:
			return errno
		}
	}
}

// Consultar pregunta al kernel el formato actual de la pantalla.
func Consultar(fb *os.File) (Formato, error) {
	var v infoVariable
	if err := ioctl(fb, fbioGetVScreenInfo, unsafe.Pointer(&v)); err != nil {
		return Formato{}, fmt.Errorf("FBIOGET_VSCREENINFO: %w", err)
	}
	var f infoFija
	if err := ioctl(fb, fbioGetFScreenInfo, unsafe.Pointer(&f)); err != nil {
		return Formato{}, fmt.Errorf("FBIOGET_FSCREENINFO: %w", err)
	}

	switch v.BitsPorPixel {
	case 16, 24, 32:
	default:
		return Formato{}, fmt.Errorf("formato no soportado: %d bits por píxel", v.BitsPorPixel)
	}
	if v.Rojo.Longitud == 0 || v.Verde.Longitud == 0 || v.Azul.Longitud == 0 {
		return Formato{}, fmt.Errorf("formato no soportado: el kernel no indica los bits de cada color")
	}

	return Formato{
		Ancho:      int(v.Ancho),
		Alto:       int(v.Alto),
		DesplazY:   int(v.DesplazY),
		BytesLinea: int(f.LongitudLinea),
		BytesPixel: int(v.BitsPorPixel / 8),
		Rojo:       v.Rojo,
		Verde:      v.Verde,
		Azul:       v.Azul,
	}, nil
}

// Extraer saca un color del píxel y lo lleva a la escala 0-255. En RGB565, por
// ejemplo, el rojo tiene 5 bits: su máximo, 31, tiene que acabar siendo 255.
func (b Campo) Extraer(pixel uint32) uint8 {
	maximo := uint32(1)<<b.Longitud - 1
	return uint8((pixel >> b.Desplazamiento & maximo) * 255 / maximo)
}

// Empaquetar es la operación inversa: lleva un color de 0-255 a los bits que
// ocupa en el píxel. Los tres colores se juntan con |. Sumar 127, la mitad de
// 255, hace que la división redondee al valor más cercano en vez de truncar.
func (b Campo) Empaquetar(valor uint8) uint32 {
	maximo := uint32(1)<<b.Longitud - 1
	return (uint32(valor)*maximo + 127) / 255 << b.Desplazamiento
}
