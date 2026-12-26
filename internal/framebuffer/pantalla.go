package framebuffer

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

// La imagen PAL que genera la Pi. Cada línea dura 864 píxeles contando la parte
// que no se ve; el codificador de vídeo compuesto distingue PAL por ese número.
const (
	anchoPAL  = 720
	altoPAL   = 576
	totalHPAL = 864
)

// Pantalla dibuja en la salida de vídeo compuesto con DRM/KMS. Tiene dos
// imágenes: una se ve en la CRT y en la otra se prepara el cuadro siguiente.
type Pantalla struct {
	Formato
	salida
	anterior estadoCRTC // Lo que se veía antes de Abrir, normalmente la consola.
	imagenes [2]imagen
	oculta   int // Índice de la imagen que no se está viendo.
}

type imagen struct {
	id  uint32
	mem []byte
}

// salida es la tarjeta abierta y las piezas que llevan la imagen hasta el cable.
type salida struct {
	tarjeta  *os.File
	conector uint32
	crtc     uint32
	modo     modoVideo
}

// Abrir toma el control de la pantalla y la deja en negro. Mientras esté abierta
// ningún otro programa puede usarla, y la consola deja de verse.
func Abrir() (*Pantalla, error) {
	tarjeta, err := abrirTarjeta()
	if err != nil {
		return nil, err
	}
	p := &Pantalla{salida: salida{tarjeta: tarjeta}}
	if err := p.preparar(); err != nil {
		return nil, errors.Join(err, p.liberar())
	}
	return p, nil
}

// Lienzo devuelve la memoria de la imagen oculta, para dibujar en ella. Hay que
// pedirlo de nuevo después de cada Mostrar y pintar el cuadro entero: lo que
// contiene es el penúltimo cuadro, no el último.
//
// Es memoria de vídeo, sin caché: escribir seguido es rápido, pero leer es lento.
func (p *Pantalla) Lienzo() []byte {
	return p.imagenes[p.oculta].mem[:p.BytesLinea*p.Alto]
}

// Mostrar enseña la imagen oculta y espera a que el cambio se haya hecho. El
// hardware cambia entre un campo y el siguiente, nunca a mitad de imagen, así
// que esta espera también marca el ritmo del programa.
func (p *Pantalla) Mostrar() error {
	cambio := cambioImagen{CRTC: p.crtc, Imagen: p.imagenes[p.oculta].id, Marcas: avisarCambio}
	if err := ioctl(p.tarjeta, drmPageFlip, unsafe.Pointer(&cambio)); err != nil {
		return fmt.Errorf("PAGE_FLIP: %w", err)
	}

	// La petición vuelve enseguida. El aviso de que se ha cumplido llega después
	// como un drm_event_vblank de 32 bytes que se lee de la propia tarjeta.
	var aviso [32]byte
	if _, err := p.tarjeta.Read(aviso[:]); err != nil {
		return fmt.Errorf("esperar el cambio de imagen: %w", err)
	}
	if tipo := binary.LittleEndian.Uint32(aviso[:]); tipo != eventoCambio {
		return fmt.Errorf("esperar el cambio de imagen: evento %d inesperado", tipo)
	}

	p.oculta = 1 - p.oculta
	return nil
}

// Cerrar devuelve la pantalla a lo que mostraba antes y libera la memoria.
func (p *Pantalla) Cerrar() error {
	var err error
	if p.anterior.ModoValido != 0 && p.anterior.Imagen != 0 {
		// El kernel también recupera la consola al cerrarse la tarjeta, pero solo si
		// ningún otro programa la tiene abierta. Hacerlo aquí no depende de eso.
		err = p.activar(p.anterior.Imagen, p.anterior.X, p.anterior.Y, p.anterior.Modo)
	}
	return errors.Join(err, p.liberar())
}

func abrirTarjeta() (*os.File, error) {
	ruta, err := buscarTarjeta()
	if err != nil {
		return nil, err
	}
	return os.OpenFile(ruta, os.O_RDWR, 0)
}

// buscarTarjeta localiza el dispositivo que tiene la salida de vídeo compuesto.
// La Pi 4 tiene dos, vídeo y 3D, y su número puede cambiar entre arranques.
func buscarTarjeta() (string, error) {
	// Linux crea una carpeta por conector, por ejemplo card1-Composite-1.
	rutas, err := filepath.Glob("/sys/class/drm/card*-Composite-*")
	if err != nil {
		return "", err
	}
	if len(rutas) == 0 {
		return "", errors.New("no hay salida de vídeo compuesto: revisar docs/init.md")
	}
	tarjeta, _, _ := strings.Cut(filepath.Base(rutas[0]), "-")
	return "/dev/dri/" + tarjeta, nil
}

func (p *Pantalla) preparar() error {
	if err := p.buscarSalida(); err != nil {
		return err
	}

	p.anterior.ID = p.crtc
	if err := ioctl(p.tarjeta, drmGetCRTC, unsafe.Pointer(&p.anterior)); err != nil {
		return fmt.Errorf("GETCRTC: %w", err)
	}

	for i := range p.imagenes {
		if err := p.crearImagen(&p.imagenes[i]); err != nil {
			return err
		}
	}

	err := p.activar(p.imagenes[0].id, 0, 0, p.modo)
	if errors.Is(err, syscall.EACCES) {
		return fmt.Errorf("otro programa está usando la pantalla: %w", err)
	}
	p.oculta = 1
	return err
}

// buscarSalida elige las tres piezas que hay entre la memoria y el cable:
// CRTC -> codificador -> conector.
func (s *salida) buscarSalida() error {
	// Las listas se piden dos veces: la primera sin sitio para guardarlas, para
	// saber cuántos elementos hay, y la segunda con el espacio ya reservado.
	var total recursosDRM
	if err := ioctl(s.tarjeta, drmGetResources, unsafe.Pointer(&total)); err != nil {
		return fmt.Errorf("GETRESOURCES: %w", err)
	}
	crtcs := make([]uint32, total.NumCRTCs)
	conectores := make([]uint32, total.NumConectores)

	var fijador runtime.Pinner
	defer fijador.Unpin()
	listas := recursosDRM{
		CRTCs:         direccion(&fijador, crtcs),
		NumCRTCs:      total.NumCRTCs,
		Conectores:    direccion(&fijador, conectores),
		NumConectores: total.NumConectores,
	}
	if err := ioctl(s.tarjeta, drmGetResources, unsafe.Pointer(&listas)); err != nil {
		return fmt.Errorf("GETRESOURCES: %w", err)
	}

	for _, id := range conectores {
		// No se mira si está conectado: por vídeo compuesto la Pi no puede saber
		// si hay un televisor al otro lado.
		tipo, modos, codificadores, err := s.consultarConector(id)
		if err != nil {
			return err
		}
		if tipo != conectorCompuesto {
			continue
		}
		s.conector = id
		if s.modo, err = elegirModo(modos); err != nil {
			return err
		}
		s.crtc, err = s.elegirCRTC(codificadores, crtcs)
		return err
	}
	return errors.New("la tarjeta no tiene conector de vídeo compuesto")
}

func (s *salida) consultarConector(id uint32) (tipo uint32, modos []modoVideo, codificadores []uint32, err error) {
	total := infoConector{ID: id}
	if err := ioctl(s.tarjeta, drmGetConnector, unsafe.Pointer(&total)); err != nil {
		return 0, nil, nil, fmt.Errorf("GETCONNECTOR: %w", err)
	}
	modos = make([]modoVideo, total.NumModos)
	codificadores = make([]uint32, total.NumCodificadores)

	var fijador runtime.Pinner
	defer fijador.Unpin()
	listas := infoConector{
		ID:               id,
		Modos:            direccion(&fijador, modos),
		NumModos:         total.NumModos,
		Codificadores:    direccion(&fijador, codificadores),
		NumCodificadores: total.NumCodificadores,
	}
	if err := ioctl(s.tarjeta, drmGetConnector, unsafe.Pointer(&listas)); err != nil {
		return 0, nil, nil, fmt.Errorf("GETCONNECTOR: %w", err)
	}
	return listas.Tipo, modos, codificadores, nil
}

// elegirModo busca el modo PAL. La lista también trae el de NTSC, 720x480.
func elegirModo(modos []modoVideo) (modoVideo, error) {
	for _, m := range modos {
		if m.Ancho == anchoPAL && m.Alto == altoPAL && m.TotalH == totalHPAL && m.Marcas&modoEntrelazado != 0 {
			return m, nil
		}
	}
	return modoVideo{}, errors.New("la salida no ofrece el modo PAL 720x576: revisar docs/init.md")
}

// elegirCRTC devuelve el primer CRTC que se puede unir a uno de los codificadores.
func (s *salida) elegirCRTC(codificadores, crtcs []uint32) (uint32, error) {
	for _, id := range codificadores {
		c := infoCodificador{ID: id}
		if err := ioctl(s.tarjeta, drmGetEncoder, unsafe.Pointer(&c)); err != nil {
			return 0, fmt.Errorf("GETENCODER: %w", err)
		}
		// El bit 0 es el primer CRTC de la lista, el bit 1 el segundo, etc.
		if i := bits.TrailingZeros32(c.CRTCsPosibles); i < len(crtcs) {
			return crtcs[i], nil
		}
	}
	return 0, errors.New("ningún CRTC puede usar la salida de vídeo compuesto")
}

// crearImagen reserva memoria de vídeo, la registra como imagen que se puede
// mostrar y la hace visible dentro del programa.
func (p *Pantalla) crearImagen(img *imagen) error {
	// La memoria "dumb" es la más simple de DRM: lineal y accesible con mmap, sin
	// aceleración 3D. El kernel la entrega a cero, es decir, en negro.
	nueva := memoriaNueva{Ancho: anchoPAL, Alto: altoPAL, BitsPorPixel: 32}
	if err := ioctl(p.tarjeta, drmCreateDumb, unsafe.Pointer(&nueva)); err != nil {
		return fmt.Errorf("CREATE_DUMB: %w", err)
	}

	// Hasta aquí son solo bytes. ADDFB2 indica cómo interpretarlos.
	registro := imagenNueva{
		Ancho:      anchoPAL,
		Alto:       altoPAL,
		Formato:    formatoXRGB8888,
		Memorias:   [4]uint32{nueva.Memoria},
		BytesLinea: [4]uint32{nueva.BytesLinea},
	}
	if err := ioctl(p.tarjeta, drmAddFB2, unsafe.Pointer(&registro)); err != nil {
		return fmt.Errorf("ADDFB2: %w", err)
	}
	img.id = registro.ID

	// La tarjeta es un solo fichero con muchas memorias. La posición que devuelve
	// MAP_DUMB no es real: solo le dice a mmap cuál de ellas se quiere.
	mapa := memoriaMapa{Memoria: nueva.Memoria}
	if err := ioctl(p.tarjeta, drmMapDumb, unsafe.Pointer(&mapa)); err != nil {
		return fmt.Errorf("MAP_DUMB: %w", err)
	}
	mem, err := syscall.Mmap(int(p.tarjeta.Fd()), int64(mapa.Posicion), int(nueva.Tamano),
		syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		return fmt.Errorf("mmap: %w", err)
	}
	img.mem = mem

	p.Formato = colores[formatoXRGB8888]
	p.Ancho, p.Alto = anchoPAL, altoPAL
	p.BytesLinea = int(nueva.BytesLinea)
	return nil
}

// activar conecta una imagen, el CRTC y el conector, y pone el modo de vídeo.
func (p *Pantalla) activar(imagen, x, y uint32, modo modoVideo) error {
	var fijador runtime.Pinner
	defer fijador.Unpin()
	estado := estadoCRTC{
		ID:            p.crtc,
		Imagen:        imagen,
		X:             x,
		Y:             y,
		Conectores:    direccion(&fijador, []uint32{p.conector}),
		NumConectores: 1,
		ModoValido:    1,
		Modo:          modo,
	}
	if err := ioctl(p.tarjeta, drmSetCRTC, unsafe.Pointer(&estado)); err != nil {
		return fmt.Errorf("SETCRTC: %w", err)
	}
	return nil
}

// liberar cierra la tarjeta. El kernel borra con ella las imágenes y su memoria,
// pero solo si antes se deshacen los mmap: cada uno mantiene el fichero abierto.
func (p *Pantalla) liberar() error {
	var errs []error
	for i := range p.imagenes {
		if p.imagenes[i].mem != nil {
			errs = append(errs, syscall.Munmap(p.imagenes[i].mem))
			p.imagenes[i].mem = nil
		}
	}
	return errors.Join(append(errs, p.tarjeta.Close())...)
}
