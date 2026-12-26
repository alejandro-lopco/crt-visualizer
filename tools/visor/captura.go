package main

import (
	"image"

	"github.com/alejandro-lopco/crt-visualizer/internal/drm"
)

// cuadro es una copia de la pantalla junto con los datos para interpretarla.
type cuadro struct {
	drm.Formato
	datos []byte
}

// capturar copia lo que se ve ahora mismo en la pantalla.
func capturar(lector *drm.Lector) (*cuadro, error) {
	formato, datos, err := lector.Leer()
	if err != nil {
		return nil, err
	}
	return &cuadro{Formato: formato, datos: datos}, nil
}

// imagen convierte los píxeles del formato de la pantalla a RGB de 8 bits.
func (c *cuadro) imagen() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, c.Ancho, c.Alto))
	for y := range c.Alto {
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
