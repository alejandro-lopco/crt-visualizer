package framebuffer

import (
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"syscall"
	"unsafe"
)

// ErrSinPermiso indica que el kernel no deja leer la imagen de otro programa.
var ErrSinPermiso = errors.New("leer la pantalla con DRM/KMS necesita sudo")

// Lector copia lo que se ve en la pantalla, lo haya dibujado la consola o un
// programa con DRM/KMS. No la controla: se puede usar a la vez que ellos.
//
// Un Lector vacío ya sirve: la primera lectura abre la tarjeta.
type Lector struct {
	mu sync.Mutex // Leer puede llamarse desde varias goroutines.
	salida
}

// Leer devuelve los píxeles visibles, sin relleno entre líneas, y su formato.
func (l *Lector) Leer() (Formato, []byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	// La pantalla puede cambiar entre una petición y la siguiente. En ese caso se
	// empieza de nuevo.
	for range 3 {
		if l.tarjeta == nil {
			if err := l.abrir(); err != nil {
				return Formato{}, nil, err
			}
		}

		visible := estadoCRTC{ID: l.crtc}
		if err := ioctl(l.tarjeta, drmGetCRTC, unsafe.Pointer(&visible)); err != nil {
			return Formato{}, nil, fmt.Errorf("GETCRTC: %w", err)
		}
		if visible.Imagen == 0 {
			// Un programa ha terminado sin Cerrar y su imagen ha desaparecido con él.
			// El kernel recupera la consola cuando ya nadie tiene la tarjeta abierta,
			// así que hay que soltarla para no dejar la CRT en negro.
			if err := l.cerrar(); err != nil {
				return Formato{}, nil, err
			}
			continue
		}

		formato, datos, err := l.copiar(visible)
		if errors.Is(err, syscall.ENOENT) {
			continue // La imagen se ha borrado después de GETCRTC.
		}
		return formato, datos, err
	}
	return Formato{}, nil, errors.New("la pantalla no muestra ninguna imagen")
}

// Cerrar suelta la tarjeta.
func (l *Lector) Cerrar() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.cerrar()
}

func (l *Lector) abrir() error {
	tarjeta, err := abrirTarjeta()
	if err != nil {
		return err
	}
	l.tarjeta = tarjeta

	// Si nadie más usa la tarjeta, abrirla convierte a este programa en su master,
	// y los demás no podrían dibujar. Se renuncia enseguida. EINVAL y EACCES
	// indican que el master ya era otro, que es justo lo que se busca.
	err = ioctl(tarjeta, drmDropMaster, nil)
	if err != nil && !errors.Is(err, syscall.EINVAL) && !errors.Is(err, syscall.EACCES) {
		return errors.Join(fmt.Errorf("DROP_MASTER: %w", err), l.cerrar())
	}
	if err := l.buscarSalida(); err != nil {
		return errors.Join(err, l.cerrar())
	}
	return nil
}

func (l *Lector) cerrar() error {
	if l.tarjeta == nil {
		return nil
	}
	err := l.tarjeta.Close()
	l.tarjeta = nil
	return err
}

// copiar lleva a memoria normal la parte visible de una imagen.
func (l *Lector) copiar(visible estadoCRTC) (Formato, []byte, error) {
	img := imagenNueva{ID: visible.Imagen}
	if err := ioctl(l.tarjeta, drmGetFB2, unsafe.Pointer(&img)); err != nil {
		return Formato{}, nil, fmt.Errorf("GETFB2: %w", err)
	}
	// Sin permiso no hay error: el kernel da el tamaño, pero no la memoria.
	if img.Memorias[0] == 0 {
		return Formato{}, nil, ErrSinPermiso
	}
	// Cada GETFB2 abre la memoria otra vez. Si no se cerrara, se acumularían.
	defer func() {
		for _, memoria := range img.Memorias {
			if memoria != 0 {
				cierre := memoriaCierre{Memoria: memoria}
				ioctl(l.tarjeta, drmGemClose, unsafe.Pointer(&cierre))
			}
		}
	}()

	formato, conocido := colores[img.Formato]
	if !conocido {
		return Formato{}, nil, fmt.Errorf("formato no soportado: %q", binary.LittleEndian.AppendUint32(nil, img.Formato))
	}
	// Un modificador distinto de 0 indica que los píxeles no van línea a línea,
	// sino en bloques, como los guarda el hardware 3D.
	if img.Modificadores[0] != 0 {
		return Formato{}, nil, fmt.Errorf("formato no soportado: modificador %#x", img.Modificadores[0])
	}

	mapa := memoriaMapa{Memoria: img.Memorias[0]}
	if err := ioctl(l.tarjeta, drmMapDumb, unsafe.Pointer(&mapa)); err != nil {
		return Formato{}, nil, fmt.Errorf("MAP_DUMB: %w", err)
	}
	inicio, bytesLinea := int(img.Posiciones[0]), int(img.BytesLinea[0])
	mem, err := syscall.Mmap(int(l.tarjeta.Fd()), int64(mapa.Posicion), inicio+bytesLinea*int(img.Alto),
		syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		return Formato{}, nil, fmt.Errorf("mmap: %w", err)
	}
	defer syscall.Munmap(mem)

	// La imagen puede ser mayor que la pantalla, y entonces solo se ve una parte.
	formato.Ancho = int(min(uint32(visible.Modo.Ancho), img.Ancho-visible.X))
	formato.Alto = int(min(uint32(visible.Modo.Alto), img.Alto-visible.Y))
	formato.BytesLinea = formato.Ancho * formato.BytesPixel
	inicio += int(visible.Y)*bytesLinea + int(visible.X)*formato.BytesPixel

	datos := make([]byte, 0, formato.BytesLinea*formato.Alto)
	for y := range formato.Alto {
		linea := mem[inicio+y*bytesLinea:]
		datos = append(datos, linea[:formato.BytesLinea]...)
	}
	return formato, datos, nil
}
