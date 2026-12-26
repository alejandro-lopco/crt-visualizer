package framebuffer

import (
	"encoding/binary"
	"testing"
	"time"
	"unsafe"
)

// Si una estructura no mide lo mismo que en C, el kernel no da ningún error: lee y
// escribe campos cambiados. Los tamaños son los de <drm/drm_mode.h>.
func TestTamanos(t *testing.T) {
	for _, c := range []struct {
		nombre         string
		tamano, espera uintptr
	}{
		{"drm_mode_card_res", unsafe.Sizeof(recursosDRM{}), 64},
		{"drm_mode_modeinfo", unsafe.Sizeof(modoVideo{}), 68},
		{"drm_mode_get_connector", unsafe.Sizeof(infoConector{}), 80},
		{"drm_mode_get_encoder", unsafe.Sizeof(infoCodificador{}), 20},
		{"drm_mode_crtc", unsafe.Sizeof(estadoCRTC{}), 104},
		{"drm_mode_create_dumb", unsafe.Sizeof(memoriaNueva{}), 32},
		{"drm_mode_map_dumb", unsafe.Sizeof(memoriaMapa{}), 16},
		{"drm_gem_close", unsafe.Sizeof(memoriaCierre{}), 8},
		{"drm_mode_fb_cmd2", unsafe.Sizeof(imagenNueva{}), 104},
		{"drm_mode_crtc_page_flip", unsafe.Sizeof(cambioImagen{}), 24},
	} {
		if c.tamano != c.espera {
			t.Errorf("%s: %d bytes, tiene que medir %d", c.nombre, c.tamano, c.espera)
		}
	}
}

func TestElegirModo(t *testing.T) {
	ntsc := modoVideo{Ancho: 720, Alto: 480, TotalH: 858, Marcas: modoEntrelazado}
	pal := modoVideo{Ancho: 720, Alto: 576, TotalH: 864, Marcas: modoEntrelazado}
	progresivo := modoVideo{Ancho: 720, Alto: 576, TotalH: 864}

	if m, err := elegirModo([]modoVideo{ntsc, progresivo, pal}); err != nil || m != pal {
		t.Errorf("elegirModo = %+v, %v; tiene que ser el modo PAL", m, err)
	}
	if _, err := elegirModo([]modoVideo{ntsc}); err == nil {
		t.Error("sin modo PAL tiene que devolver un error")
	}
}

// TestPantalla muestra durante unos 5 segundos ocho barras de color y una línea
// blanca que se mueve. Si la línea se ve partida, los cambios no van sincronizados.
func TestPantalla(t *testing.T) {
	if _, err := buscarTarjeta(); err != nil {
		t.Skip(err)
	}
	p, err := Abrir()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := p.Cerrar(); err != nil {
			t.Error(err)
		}
	}()
	t.Logf("%s: conector %d, CRTC %d, %d bytes por línea", p.tarjeta.Name(), p.conector, p.crtc, p.BytesLinea)

	// El fondo se prepara en memoria normal y se copia entero en cada cuadro.
	fondo := make([]byte, p.BytesLinea*p.Alto)
	for y := range p.Alto {
		for x := range p.Ancho {
			barra := 7 - x*8/p.Ancho // De blanco (7) a negro (0).
			pixel := p.Verde.Empaquetar(uint8(barra>>2&1)*255) |
				p.Rojo.Empaquetar(uint8(barra>>1&1)*255) |
				p.Azul.Empaquetar(uint8(barra&1)*255)
			binary.LittleEndian.PutUint32(fondo[y*p.BytesLinea+x*p.BytesPixel:], pixel)
		}
	}

	const cuadros, grosor = 250, 8
	inicio := time.Now()
	for i := range cuadros {
		lienzo := p.Lienzo()
		copy(lienzo, fondo)
		x := i * 4 % (p.Ancho - grosor)
		for y := range p.Alto {
			for dx := range grosor {
				binary.LittleEndian.PutUint32(lienzo[y*p.BytesLinea+(x+dx)*p.BytesPixel:], 0xFFFFFF)
			}
		}

		dibujada := p.imagenes[p.oculta].id
		if err := p.Mostrar(); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			visible := estadoCRTC{ID: p.crtc}
			if err := ioctl(p.tarjeta, drmGetCRTC, unsafe.Pointer(&visible)); err != nil {
				t.Fatal(err)
			}
			if visible.Imagen != dibujada {
				t.Errorf("se ve la imagen %d y se ha dibujado la %d", visible.Imagen, dibujada)
			}
		}
	}
	// PAL tiene 50 campos por segundo, así que se esperan unos 20 ms por cuadro.
	t.Logf("%d cuadros, %v por cuadro", cuadros, time.Since(inicio)/cuadros)
}
