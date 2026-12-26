// Visor muestra en el navegador del PC lo que se ve en la pantalla de la Pi.
// Necesita sudo: el kernel no deja leer la imagen de otro programa sin él.
package main

import (
	_ "embed"
	"fmt"
	"hash/crc32"
	"image/png"
	"log"
	"net/http"
	"time"

	"github.com/alejandro-lopco/crt-visualizer/internal/drm"
)

const (
	// Solo acepta conexiones de la propia Pi. El PC llega por el túnel SSH.
	direccion = "127.0.0.1:8080"
	// Pausa entre lecturas mientras no hay cambios: 25 por segundo, como PAL.
	intervalo = 40 * time.Millisecond
	// Sin cambios se responde igualmente cada cierto tiempo, para que el
	// navegador sepa que la conexión sigue viva.
	esperaMaxima = 10 * time.Second
)

// El contenido HTML va dentro del binario: solo hay que copiar un fichero a la Pi.
//
//go:embed index.html
var pagina []byte

func main() {
	var lector drm.Lector

	// Una captura de prueba, para avisar aquí y no en el navegador si algo falla.
	c, err := capturar(&lector)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Pantalla: %dx%d, %d bits por píxel, %d bytes por línea\n",
		c.Ancho, c.Alto, c.BytesPixel*8, c.BytesLinea)
	fmt.Printf("Abrir http://%s en el PC. Ctrl+C para salir.\n", direccion)

	log.Fatal(http.ListenAndServe(direccion, rutas(&lector)))
}

func rutas(lector *drm.Lector) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(pagina)
	})
	mux.HandleFunc("GET /cuadro", func(w http.ResponseWriter, r *http.Request) {
		enviarCuadro(w, r, lector)
	})
	return mux
}

// enviarCuadro responde con un PNG en cuanto la pantalla es distinta de la que
// ya tiene el navegador, que la identifica con el parámetro "visto".
func enviarCuadro(w http.ResponseWriter, r *http.Request, lector *drm.Lector) {
	visto := r.URL.Query().Get("visto")
	limite := time.Now().Add(esperaMaxima)

	for {
		c, err := capturar(lector)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		// Comparar una suma de los bytes evita crear un PNG si nada ha cambiado.
		huella := fmt.Sprintf("%08x", crc32.ChecksumIEEE(c.datos))
		if huella != visto {
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Huella", huella)
			// Se comprime poco para gastar menos procesador en la Pi.
			codificador := png.Encoder{CompressionLevel: png.BestSpeed}
			if err := codificador.Encode(w, c.imagen()); err != nil {
				log.Print("enviar PNG: ", err)
			}
			return
		}

		if time.Now().After(limite) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		select {
		case <-r.Context().Done(): // El navegador se ha ido.
			return
		case <-time.After(intervalo):
		}
	}
}
