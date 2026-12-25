package main

import (
	"fmt"
	"image"
	"os"
	"syscall"
	"unsafe"
)

// Números de las peticiones ioctl, definidos en <linux/fb.h>.
const (
	fbioGetVScreenInfo = 0x4600
	fbioGetFScreenInfo = 0x4602
)

// campo es fb_bitfield: qué bits del píxel ocupa un color.
type campo struct {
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
	Rojo, Verde, Azul, Alfa   campo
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

// cuadro es una copia de la pantalla junto con los datos para interpretarla.
type cuadro struct {
	datos             []byte
	ancho, alto       int
	bytesLinea        int
	bytesPixel        int
	rojo, verde, azul campo
}

func ioctl(f *os.File, peticion uintptr, destino unsafe.Pointer) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), peticion, uintptr(destino))
	if errno != 0 {
		return errno
	}
	return nil
}

// capturar copia lo que se ve ahora mismo en la pantalla.
func capturar(fb *os.File) (*cuadro, error) {
	// Se pregunta en cada captura porque un programa puede cambiar DesplazY para
	// alternar entre dos imágenes (doble búfer).
	var v infoVariable
	if err := ioctl(fb, fbioGetVScreenInfo, unsafe.Pointer(&v)); err != nil {
		return nil, fmt.Errorf("FBIOGET_VSCREENINFO: %w", err)
	}
	var f infoFija
	if err := ioctl(fb, fbioGetFScreenInfo, unsafe.Pointer(&f)); err != nil {
		return nil, fmt.Errorf("FBIOGET_FSCREENINFO: %w", err)
	}

	switch v.BitsPorPixel {
	case 16, 24, 32:
	default:
		return nil, fmt.Errorf("formato no soportado: %d bits por píxel", v.BitsPorPixel)
	}
	if v.Rojo.Longitud == 0 || v.Verde.Longitud == 0 || v.Azul.Longitud == 0 {
		return nil, fmt.Errorf("formato no soportado: el kernel no indica los bits de cada color")
	}

	c := &cuadro{
		ancho:      int(v.Ancho),
		alto:       int(v.Alto),
		bytesLinea: int(f.LongitudLinea),
		bytesPixel: int(v.BitsPorPixel / 8),
		rojo:       v.Rojo,
		verde:      v.Verde,
		azul:       v.Azul,
	}

	// Se usa read y no mmap: la memoria de vídeo no pasa por la caché y leerla
	// píxel a píxel es lento. Con read el kernel la copia de una vez a RAM normal.
	c.datos = make([]byte, c.bytesLinea*c.alto)
	inicio := int64(v.DesplazY) * int64(c.bytesLinea)
	if _, err := fb.ReadAt(c.datos, inicio); err != nil {
		return nil, fmt.Errorf("leer la pantalla: %w", err)
	}
	return c, nil
}

// imagen convierte los píxeles del formato de la pantalla a RGB de 8 bits.
func (c *cuadro) imagen() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, c.ancho, c.alto))
	for y := range c.alto {
		// Una línea puede ocupar más bytes que sus píxeles visibles, por eso se
		// avanza con bytesLinea y no con ancho*bytesPixel.
		linea := c.datos[y*c.bytesLinea:]
		for x := range c.ancho {
			// El primer byte en memoria es el menos significativo (little endian).
			var pixel uint32
			for i := range c.bytesPixel {
				pixel |= uint32(linea[x*c.bytesPixel+i]) << (8 * i)
			}
			destino := img.Pix[y*img.Stride+x*4:]
			destino[0] = c.rojo.extraer(pixel)
			destino[1] = c.verde.extraer(pixel)
			destino[2] = c.azul.extraer(pixel)
			destino[3] = 255
		}
	}
	return img
}

// extraer saca un color del píxel y lo lleva a la escala 0-255. En RGB565, por
// ejemplo, el rojo tiene 5 bits: su máximo, 31, tiene que acabar siendo 255.
func (b campo) extraer(pixel uint32) uint8 {
	maximo := uint32(1)<<b.Longitud - 1
	return uint8((pixel >> b.Desplazamiento & maximo) * 255 / maximo)
}
