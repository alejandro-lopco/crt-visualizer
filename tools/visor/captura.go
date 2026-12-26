package main

import (
	"errors"
	"fmt"
	"image"
	"os"

	"github.com/alejandro-lopco/crt-visualizer/internal/framebuffer"
)

// cuadro es una copia de la pantalla junto con los datos para interpretarla.
type cuadro struct {
	framebuffer.Formato
	datos []byte
}

// elegirOrigen decide de dónde salen las capturas y devuelve la función que las
// hace. Con DRM/KMS se ve todo, pero el kernel pide sudo para leer la imagen de
// otro programa. Sin él queda /dev/fb0, que solo contiene la consola y lo que
// dibujen los programas que lo usan.
func elegirOrigen() (leer func() (*cuadro, error), origen string, err error) {
	lector := &framebuffer.Lector{}
	leer = func() (*cuadro, error) { return capturarDRM(lector) }
	_, errDRM := leer()
	if errDRM == nil {
		return leer, "DRM/KMS", nil
	}
	lector.Cerrar()

	fb, err := os.Open(framebuffer.Dispositivo)
	if err != nil {
		return nil, "", errors.Join(errDRM, err)
	}
	fmt.Printf("Aviso: %v.\nLos programas que dibujan con DRM/KMS no se verán.\n", errDRM)
	leer = func() (*cuadro, error) { return capturarFB(fb) }
	return leer, framebuffer.Dispositivo, nil
}

// capturarDRM copia lo que se ve ahora mismo en la pantalla.
func capturarDRM(lector *framebuffer.Lector) (*cuadro, error) {
	formato, datos, err := lector.Leer()
	if err != nil {
		return nil, err
	}
	return &cuadro{Formato: formato, datos: datos}, nil
}

// capturarFB copia lo que hay ahora mismo en /dev/fb0.
func capturarFB(fb *os.File) (*cuadro, error) {
	// Se pregunta en cada captura porque un programa puede cambiar DesplazY para
	// alternar entre dos imágenes (doble búfer).
	formato, err := framebuffer.Consultar(fb)
	if err != nil {
		return nil, err
	}
	c := &cuadro{Formato: formato}

	// Se usa read y no mmap: la memoria de vídeo no pasa por la caché y leerla
	// píxel a píxel es lento. Con read el kernel la copia de una vez a RAM normal.
	c.datos = make([]byte, c.BytesLinea*c.Alto)
	inicio := int64(c.DesplazY) * int64(c.BytesLinea)
	if _, err := fb.ReadAt(c.datos, inicio); err != nil {
		return nil, fmt.Errorf("leer la pantalla: %w", err)
	}
	return c, nil
}

// imagen convierte los píxeles del formato de la pantalla a RGB de 8 bits.
func (c *cuadro) imagen() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, c.Ancho, c.Alto))
	for y := range c.Alto {
		// Una línea puede ocupar más bytes que sus píxeles visibles, por eso se
		// avanza con BytesLinea y no con Ancho*BytesPixel.
		linea := c.datos[y*c.BytesLinea:]
		for x := range c.Ancho {
			// El primer byte en memoria es el menos significativo (little endian).
			var pixel uint32
			for i := range c.BytesPixel {
				pixel |= uint32(linea[x*c.BytesPixel+i]) << (8 * i)
			}
			destino := img.Pix[y*img.Stride+x*4:]
			destino[0] = c.Rojo.Extraer(pixel)
			destino[1] = c.Verde.Extraer(pixel)
			destino[2] = c.Azul.Extraer(pixel)
			destino[3] = 255
		}
	}
	return img
}
