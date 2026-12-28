// Crt-visualizer es un visualizador de audio para la CRT.
// De momento muestra un fondo provisional y una columna de bloques de prueba.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/alejandro-lopco/crt-visualizer/internal/drm"
)

func main() {
	if err := ejecutar(); err != nil {
		log.Fatal(err)
	}
}

// ejecutar no está dentro de main porque log.Fatal termina el programa sin pasar
// por los defer, y la pantalla se quedaría sin cerrar.
func ejecutar() (err error) {
	// Sin esto, Ctrl+C mata el proceso al momento y tampoco se llega a Cerrar.
	ctx, parar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer parar()

	pantalla, err := drm.Abrir()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, pantalla.Cerrar()) }()

	fmt.Println("Ctrl+C para salir.")

	fondo := dibujarFondo(pantalla.Formato) // Evitar reescritura de un fondo estático

	// Mostrar espera al siguiente campo PAL, así que el bucle da 50 vueltas por
	// segundo sin necesidad de ninguna pausa.
	for i := 0; ctx.Err() == nil; i++ {

		// El fondo tapa lo que quedaba en el lienzo, que es el penúltimo cuadro.
		lienzo := pantalla.Lienzo()
		copy(lienzo, fondo)

		dibujarBloques(pantalla.Formato, lienzo, bloquesEncendidos(i))

		if err := pantalla.Mostrar(); err != nil {
			return err
		}
	}
	return nil
}
