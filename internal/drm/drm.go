// Package drm da acceso a la pantalla de la Pi con DRM/KMS, el sistema gráfico de
// Linux. Abrir dibuja en ella y Lector copia lo que se ve. Los métodos de Campo
// convierten colores entre el formato de la imagen y RGB de 8 bits.
package drm

import (
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

// Los números de las peticiones de DRM los forma la macro _IOWR de C:
//
//	bits 30-31  sentido: 3, el kernel lee la estructura y también la rellena;
//	            1, solo la lee; 0, no hay estructura
//	bits 16-29  tamaño de la estructura
//	bits  8-15  letra del subsistema: 'd'
//	bits  0-7   número de la operación
//
// En Go, unsafe.Sizeof es una constante y el compilador hace la misma cuenta.
const (
	iowrDRM = 3<<30 | 'd'<<8

	drmGetResources = iowrDRM | 0xA0 | unsafe.Sizeof(recursosDRM{})<<16
	drmGetCRTC      = iowrDRM | 0xA1 | unsafe.Sizeof(estadoCRTC{})<<16
	drmSetCRTC      = iowrDRM | 0xA2 | unsafe.Sizeof(estadoCRTC{})<<16
	drmGetEncoder   = iowrDRM | 0xA6 | unsafe.Sizeof(infoCodificador{})<<16
	drmGetConnector = iowrDRM | 0xA7 | unsafe.Sizeof(infoConector{})<<16
	drmPageFlip     = iowrDRM | 0xB0 | unsafe.Sizeof(cambioImagen{})<<16
	drmCreateDumb   = iowrDRM | 0xB2 | unsafe.Sizeof(memoriaNueva{})<<16
	drmMapDumb      = iowrDRM | 0xB3 | unsafe.Sizeof(memoriaMapa{})<<16
	drmAddFB2       = iowrDRM | 0xB8 | unsafe.Sizeof(imagenNueva{})<<16
	drmGetFB2       = iowrDRM | 0xCE | unsafe.Sizeof(imagenNueva{})<<16

	drmGemClose   = 1<<30 | 'd'<<8 | 0x09 | unsafe.Sizeof(memoriaCierre{})<<16
	drmDropMaster = 'd'<<8 | 0x1F
)

const (
	conectorCompuesto = 5      // DRM_MODE_CONNECTOR_Composite
	modoEntrelazado   = 1 << 4 // DRM_MODE_FLAG_INTERLACE
	avisarCambio      = 1      // DRM_MODE_PAGE_FLIP_EVENT
	eventoCambio      = 2      // DRM_EVENT_FLIP_COMPLETE
)

// DRM identifica cada formato con cuatro letras, la primera en el byte bajo.
const (
	formatoRGB565   = 0x36314752 // "RG16", el de la consola.
	formatoXRGB8888 = 0x34325258 // "XR24", el que usa Abrir.
	formatoARGB8888 = 0x34325241 // "AR24", igual pero con transparencia.
)

// colores indica cómo son los píxeles de cada formato.
var colores = map[uint32]Formato{
	formatoRGB565: {
		BytesPixel: 2,
		Rojo:       Campo{Desplazamiento: 11, Longitud: 5},
		Verde:      Campo{Desplazamiento: 5, Longitud: 6},
		Azul:       Campo{Desplazamiento: 0, Longitud: 5},
	},
	formatoXRGB8888: rgb32,
	formatoARGB8888: rgb32,
}

var rgb32 = Formato{
	BytesPixel: 4,
	Rojo:       Campo{Desplazamiento: 16, Longitud: 8},
	Verde:      Campo{Desplazamiento: 8, Longitud: 8},
	Azul:       Campo{Desplazamiento: 0, Longitud: 8},
}

// Las estructuras siguen el orden y los tamaños de <drm/drm_mode.h>. Los campos
// uint64 con una lista son direcciones de memoria: se rellenan con direccion.

// recursosDRM es drm_mode_card_res: las piezas de vídeo que tiene la tarjeta.
type recursosDRM struct {
	Imagenes, CRTCs, Conectores, Codificadores             uint64
	NumImagenes, NumCRTCs, NumConectores, NumCodificadores uint32
	AnchoMin, AnchoMax, AltoMin, AltoMax                   uint32
}

// modoVideo es drm_mode_modeinfo: el tamaño visible y los tiempos de la señal.
type modoVideo struct {
	Reloj                                        uint32 // Píxeles por segundo, en miles.
	Ancho, InicioSincH, FinSincH, TotalH, SesgoH uint16
	Alto, InicioSincV, FinSincV, TotalV, Repetir uint16
	Refresco, Marcas, Tipo                       uint32
	Nombre                                       [32]byte
}

// infoConector es drm_mode_get_connector: una salida física y sus modos.
type infoConector struct {
	Codificadores, Modos, Propiedades, Valores uint64
	NumModos, NumPropiedades, NumCodificadores uint32
	Codificador, ID, Tipo, NumTipo, Estado     uint32
	AnchoMM, AltoMM, Subpixel, _               uint32
}

// infoCodificador es drm_mode_get_encoder: lo que une un CRTC con un conector.
type infoCodificador struct {
	ID, Tipo, CRTC uint32
	CRTCsPosibles  uint32 // Un bit por CRTC, en el orden de recursosDRM.
	Clones         uint32
}

// estadoCRTC es drm_mode_crtc. El CRTC es el circuito que recorre la memoria de
// una imagen y genera la señal con los tiempos de un modo.
type estadoCRTC struct {
	Conectores    uint64
	NumConectores uint32
	ID            uint32
	Imagen        uint32
	X, Y          uint32
	Gamma         uint32
	ModoValido    uint32
	Modo          modoVideo
}

// memoriaNueva es drm_mode_create_dumb. El kernel rellena las dos últimas líneas.
type memoriaNueva struct {
	Alto, Ancho, BitsPorPixel, _ uint32
	Memoria, BytesLinea          uint32
	Tamano                       uint64
}

// memoriaMapa es drm_mode_map_dumb: la posición que hay que pasar a mmap.
type memoriaMapa struct {
	Memoria, _ uint32
	Posicion   uint64
}

// memoriaCierre es drm_gem_close.
type memoriaCierre struct {
	Memoria, _ uint32
}

// imagenNueva es drm_mode_fb_cmd2, que sirve para registrar una imagen y para
// consultarla. Hay cuatro de todo porque algunos formatos de vídeo reparten la
// imagen en varias memorias. RGB solo usa la primera.
type imagenNueva struct {
	ID, Ancho, Alto, Formato, Marcas uint32
	Memorias, BytesLinea, Posiciones [4]uint32
	Modificadores                    [4]uint64
}

// cambioImagen es drm_mode_crtc_page_flip.
type cambioImagen struct {
	CRTC, Imagen, Marcas, _ uint32
	Dato                    uint64
}

// direccion devuelve la dirección de una lista para guardarla en un campo de una
// estructura de DRM. Go ve ese campo como un número cualquiera, así que podría
// mover o liberar la lista antes de que el kernel escriba en ella. El fijador la
// mantiene en su sitio hasta que se llame a Unpin.
func direccion[T any](fijador *runtime.Pinner, lista []T) uint64 {
	if len(lista) == 0 {
		return 0
	}
	fijador.Pin(&lista[0])
	return uint64(uintptr(unsafe.Pointer(&lista[0])))
}

// ioctl envía una petición al kernel. La estructura de destino tiene que ser la
// que corresponde a ese número.
func ioctl(f *os.File, peticion uintptr, destino unsafe.Pointer) error {
	for {
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), peticion, uintptr(destino))
		switch errno {
		case 0:
			return nil
		case syscall.EINTR:
			// Una señal ha interrumpido la llamada: se repite. Puede pasar en
			// cualquier momento, porque el runtime de Go envía señales a sus hilos.
		default:
			return errno
		}
	}
}
