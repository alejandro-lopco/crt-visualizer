package main

import (
	"encoding/binary"

	"github.com/alejandro-lopco/crt-visualizer/internal/drm"
)

const (
	celda = 48 // Lado de cada cuadro de la rejilla: caben 15x12 en 720x576.
	// Con un solo píxel, las líneas horizontales parpadearían: cada campo PAL
	// contiene solo la mitad de las líneas.
	grosor = 2
	gris   = 80 // Brillo de la rejilla, de 0 a 255.
)

// dibujarFondo crea el fondo provisional: negro con una rejilla gris, que sirve
// para ver cuánto recorta el televisor por los bordes.
//
// Lo devuelve en memoria normal y con la misma forma que el lienzo, para poder
// copiarlo entero en cada cuadro. Los píxeles tienen que ser de 32 bits, que es
// lo que siempre da drm.Abrir.
func dibujarFondo(f drm.Formato) []byte {
	// Go entrega la memoria a cero, que es negro: solo hay que pintar la rejilla.
	fondo := make([]byte, f.BytesLinea*f.Alto)
	rejilla := f.Rojo.Empaquetar(gris) | f.Verde.Empaquetar(gris) | f.Azul.Empaquetar(gris)

	for y := range f.Alto {
		for x := range f.Ancho {
			if enRejilla(x) || enRejilla(y) {
				binary.LittleEndian.PutUint32(fondo[y*f.BytesLinea+x*f.BytesPixel:], rejilla)
			}
		}
	}
	return fondo
}

// enRejilla indica si una coordenada cae en una línea de la rejilla. Sumar media
// celda deja casi el mismo margen a los dos lados de la pantalla.
func enRejilla(n int) bool {
	return (n+celda/2)%celda < grosor
}
