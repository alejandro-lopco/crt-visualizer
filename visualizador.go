package main

import (
	"encoding/binary"

	"github.com/alejandro-lopco/crt-visualizer/internal/drm"
)

const (
	// Para cambiar el número de columnas, anchoBloque+separacionX tiene que seguir
	// siendo 640/numColumnas. Así quedan unos 48 píxeles libres a cada lado.
	numColumnas = 8 // Una por rango de frecuencias.
	numBloques  = 8 // Bloques de cada columna.
	anchoBloque = 64
	altoBloque  = 40
	separacionX = 16 // Hueco entre una columna y la siguiente.
	separacionY = 16 // Hueco entre un bloque y el siguiente de la misma columna.

	cuadrosPorPaso = 10 // Cuadros entre un cambio y el siguiente: 5 son 0,1 s.
)

// dibujarBloques pinta en el lienzo las columnas de bloques, centradas en la
// pantalla. niveles dice cuántos bloques se encienden en cada columna, contando
// desde abajo; los apagados no se dibujan.
//
// Es un array y no un slice para que el compilador compruebe que hay un nivel por
// columna.
func dibujarBloques(f drm.Formato, lienzo []byte, niveles [numColumnas]int) {
	const (
		anchoTotal = numColumnas*(anchoBloque+separacionX) - separacionX
		altoTotal  = numBloques*(altoBloque+separacionY) - separacionY
	)
	izquierda := (f.Ancho - anchoTotal) / 2
	abajo := (f.Alto+altoTotal)/2 - altoBloque // Línea superior del primer bloque.
	color := f.Rojo.Empaquetar(64) | f.Verde.Empaquetar(240) | f.Azul.Empaquetar(255)

	for columna, encendidos := range niveles {
		x := izquierda + columna*(anchoBloque+separacionX)
		for i := range encendidos {
			// La línea 0 es la de arriba, así que para subir hay que restar.
			y := abajo - i*(altoBloque+separacionY)
			dibujarRectangulo(f, lienzo, x, y, anchoBloque, altoBloque, color)
		}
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

// nivelesPrueba da un nivel falso como prueba a cada columna mientras no hay audio.
// Cada una va un paso por delante de la anterior, para comprobar que son independientes.
func nivelesPrueba(cuadro int) [numColumnas]int {
	var niveles [numColumnas]int
	for columna := range niveles {
		niveles[columna] = bloquesEncendidos(cuadro + columna*cuadrosPorPaso)
	}
	return niveles
}

// bloquesEncendidos dice cuántos bloques se encienden en cada cuadro mientras no hay
// audio: sube de 0 a numBloques, baja otra vez a 0 y vuelve a empezar.
// Está funcion es temporal y posteriormente trabajará a través de lo que le llegue del audio
func bloquesEncendidos(cuadro int) int {
	paso := cuadro / cuadrosPorPaso % (2 * numBloques)
	if paso > numBloques {
		return 2*numBloques - paso
	}
	return paso
}
