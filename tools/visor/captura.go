package main

import (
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

// capturar copia lo que se ve ahora mismo en la pantalla.
func capturar(fb *os.File) (*cuadro, error) {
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
