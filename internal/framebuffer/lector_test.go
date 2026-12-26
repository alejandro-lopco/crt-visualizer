package framebuffer

import (
	"bytes"
	"errors"
	"testing"
)

// TestLector dibuja una imagen y comprueba que el lector recupera los mismos
// bytes. En la Pi necesita sudo.
func TestLector(t *testing.T) {
	if _, err := buscarTarjeta(); err != nil {
		t.Skip(err)
	}
	var l Lector
	defer l.Cerrar()
	consola, _, err := l.Leer()
	if errors.Is(err, ErrSinPermiso) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("consola: %dx%d, %d bits por píxel", consola.Ancho, consola.Alto, consola.BytesPixel*8)

	// El lector sigue abierto: también se comprueba que no impide dibujar.
	p, err := Abrir()
	if err != nil {
		t.Fatal(err)
	}
	dibujo := make([]byte, p.BytesLinea*p.Alto)
	for i := range dibujo {
		dibujo[i] = byte(i ^ i>>8)
	}
	copy(p.Lienzo(), dibujo)
	if err := p.Mostrar(); err != nil {
		t.Error(err)
	}

	formato, datos, err := l.Leer()
	if err != nil {
		t.Error(err)
	} else if formato.Ancho != p.Ancho || formato.Alto != p.Alto || formato.Rojo != p.Rojo {
		t.Errorf("formato leído: %+v; dibujado: %+v", formato, p.Formato)
	} else {
		for y := range p.Alto {
			leida := datos[y*formato.BytesLinea:][:formato.BytesLinea]
			if !bytes.Equal(leida, dibujo[y*p.BytesLinea:][:formato.BytesLinea]) {
				t.Errorf("la línea %d no coincide con lo dibujado", y)
				break
			}
		}
	}

	if err := p.Cerrar(); err != nil {
		t.Error(err)
	}
	if formato, _, err = l.Leer(); err != nil || formato != consola {
		t.Errorf("después de Cerrar: %+v, %v; tiene que volver la consola", formato, err)
	}
}
