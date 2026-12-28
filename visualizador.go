package main

import (
	"encoding/binary"

	"github.com/alejandro-lopco/crt-visualizer/internal/drm"
)

const (
	numBloques  = 8
	anchoBloque = 480
	altoBloque  = 40
	separacionX = 16 // Hueco entre un bloque y el siguiente entre columnas.
	separacionY = 16 // Hueco entre un bloque y el siguiente de la misma columna.

	cuadrosPorPaso = 10 // Cuadros entre un cambio y el siguiente: 5 son 0,1 s.
)

// dibujarBloques pinta en el lienzo una columna de rectángulos blancos, centrada
// en la pantalla. Solo dibuja los encendidos, contando desde abajo.
func dibujarBloques(f drm.Formato, lienzo []byte, encendidos int) {
	const altoColumna = numBloques*(altoBloque+separacionY) - separacionY
	x := (f.Ancho - anchoBloque) / 2
	abajo := (f.Alto+altoColumna)/2 - altoBloque // Línea superior del primer bloque.
	blanco := f.Rojo.Empaquetar(64) | f.Verde.Empaquetar(240) | f.Azul.Empaquetar(255)

	for i := range encendidos {
		// La línea 0 es la de arriba, así que para subir hay que restar.
		y := abajo - i*(altoBloque+separacionY)
		dibujarRectangulo(f, lienzo, x, y, anchoBloque, altoBloque, blanco)
	}
}

// dibujarRectangulo rellena un rectángulo. La esquina de arriba a la izquierda
// está en x, y.
func dibujarRectangulo(f drm.Formato, lienzo []byte, x, y, ancho, alto int, pixel uint32) {
	for fila := y; fila < y+alto; fila++ {
		for columna := x; columna < x+ancho; columna++ {
			binary.LittleEndian.PutUint32(lienzo[fila*f.BytesLinea+columna*f.BytesPixel:], pixel)
		}
	}
}

// bloquesEncendidos dice cuántos bloques se encienden en cada cuadro mientras no hay
// audio: sube de 0 a numBloques, baja otra vez a 0 y vuelve a empezar.
// Está funcion es temporal y posteriormente pasará a través de lo que le llegue el audio
func bloquesEncendidos(cuadro int) int {
	paso := cuadro / cuadrosPorPaso % (2 * numBloques)
	if paso > numBloques {
		return 2*numBloques - paso
	}
	return paso
}
