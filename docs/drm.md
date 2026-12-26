# El fichero drm.go

Este documento explica [drm.go](../internal/drm/drm.go), del paquete `internal/drm`. Describe en Go las peticiones a DRM/KMS, el sistema gráfico de Linux.

El fichero no abre la tarjeta ni dibuja. Contiene las definiciones de las peticiones y la función que las envía al kernel. Las usan [pantalla.go](../internal/drm/pantalla.go) para dibujar y [lector.go](../internal/drm/lector.go) para leer lo que se ve. Qué son el conector, el modo y el CRTC está explicado en [Dibujar con DRM/KMS](framebuffer.md#9-dibujar-con-drmkms).

1. [Qué contiene](#1-qué-contiene)
2. [Flujo del programa](#2-flujo-del-programa)
3. [Los números de las peticiones](#3-los-números-de-las-peticiones)
4. [Los formatos de color](#4-los-formatos-de-color)
5. [Las estructuras](#5-las-estructuras)
6. [Si una estructura está mal](#6-si-una-estructura-está-mal)
7. [Listas: la función direccion](#7-listas-la-función-direccion)

## 1. Qué contiene

A DRM se le habla con `ioctl`, igual que a `/dev/fb0`. La función que hace la llamada está al final del fichero, y se explica en [Consultar la pantalla desde Go](framebuffer.md#3-consultar-la-pantalla-desde-go-ioctl). Cada petición necesita un número y una estructura. En C vienen ya escritos en las cabeceras del kernel, pero Go no puede leerlas directamente, así que `drm.go` los declara a mano.

```text
     pantalla.go (dibujar)      lector.go (leer)
              └────────────┬────────────┘
                           ▼
drm.go:  números · formatos · estructuras · direccion
                           │
                           ▼
                         ioctl  ──►  kernel (vc4)
```

Los nombres están en español. Para buscar en la documentación del kernel hacen falta los originales:

| En el código | En DRM | Qué es |
| --- | --- | --- |
| `Imagen` | *framebuffer*, `fb` | Algo que se puede mostrar: una memoria con tamaño y formato |
| `Memoria` | *GEM handle*, `handle` | Los bytes, sin indicar qué contienen |
| `Codificador` | *encoder* | Lo que une un CRTC con un conector |
| `BytesLinea` | *pitch* o *stride* | Bytes que ocupa cada línea |
| `Posiciones` | *offsets* | Dónde empieza la imagen dentro de la memoria |
| `Modificadores` | *modifiers* | Cómo se ordenan los píxeles: 0 es línea a línea |

Una imagen y una memoria se identifican de forma distinta. El número de una imagen es el mismo para todos los programas que usan la tarjeta. El de una memoria solo vale para quien la ha abierto. Por eso el visor puede saber qué imagen se está viendo, pero tiene que pedir acceso a su memoria con `GETFB2`.

## 2. Flujo del programa

`drm.go` no tiene `main`. Sus definiciones intervienen en estos momentos de un programa que use el paquete:

```text
go build ─► calcula los números de las peticiones
programa ─► arranca el runtime de Go ─► prepara colores ─► main()
                                                             ├─ arranque: buscar la salida
                                                             ├─ cada cuadro o captura
                                                             └─ cierre
```

### 1. Compilación y carga, antes de `main`

1. **Números de las peticiones.** Son constantes. El compilador los calcula y quedan escritos en el binario.
2. **Tabla `colores`.** Es un mapa, y Go lo prepara al arrancar. `rgb32` aparece más abajo en el fichero, pero Go la prepara antes porque `colores` la necesita.

### 2. Arranque

`Abrir`, al dibujar, y la primera llamada a `Leer`, en el visor, buscan la salida con las mismas peticiones:

| Orden | Petición | Para qué |
| --- | --- | --- |
| 1 | `GETRESOURCES`, dos veces | Listas de CRTC y conectores |
| 2 | `GETCONNECTOR`, dos veces por conector | Encontrar el de vídeo compuesto y sus modos |
| 3 | `GETENCODER` | Saber qué CRTC puede usar |

Antes de ellas, el visor envía `DROP_MASTER` para no quedarse con el control de la pantalla.

Después de ellas, `Abrir` prepara las dos imágenes:

| Orden | Petición | Para qué |
| --- | --- | --- |
| 4 | `GETCRTC` | Guardar lo que se está viendo |
| 5 | `CREATE_DUMB` | Reservar memoria |
| 6 | `ADDFB2` | Convertirla en una imagen, con tamaño y formato |
| 7 | `MAP_DUMB` | Obtener la posición para `mmap` |
| 8 | `SETCRTC` | Mostrar la primera imagen |

Los pasos 5 a 7 se hacen una vez por imagen.

### 3. Cada cuadro o captura

- **Al dibujar**, `Mostrar` envía `PAGE_FLIP` y espera el aviso de que el cambio se ha hecho.
- **Al leer**, `Leer` envía `GETCRTC`, `GETFB2`, `MAP_DUMB` y, después de copiar los píxeles, `GEM_CLOSE`.

### 4. Cierre

`Cerrar` envía un último `SETCRTC` con lo que se veía antes. Las imágenes no se borran una a una: el kernel las libera al cerrarse la tarjeta.

## 3. Los números de las peticiones

En `/dev/fb0` los números son fijos, como `0x4600`. En DRM se forman con cuatro datos:

```text
bit   31 30  │ 29 ········ 16 │ 15 ······ 8 │ 7 ······· 0
     sentido │     tamaño     │  letra 'd'  │  operación
```

- **Sentido.** 3 si el kernel lee la estructura y también la rellena, 1 si solo la lee y 0 si no hay estructura.
- **Tamaño.** Los bytes que ocupa la estructura.
- **Letra.** Identifica el subsistema. La de DRM es `d`.
- **Operación.** Qué se pide.

Por ejemplo, `GETCRTC` es la operación `0xA1` con una estructura de 104 bytes:

| Parte | Cálculo | Resultado |
| --- | --- | --- |
| Sentido | `3 << 30` | `0xC0000000` |
| Tamaño | `104 << 16` | `0x00680000` |
| Letra | `'d' << 8` | `0x00006400` |
| Operación | `0xA1` | `0x000000A1` |
| **Número** | | **`0xC06864A1`** |

En el código, el tamaño sale de la propia estructura:

```go
drmGetCRTC = iowrDRM | 0xA1 | unsafe.Sizeof(estadoCRTC{})<<16
```

`iowrDRM` reúne el sentido y la letra, que casi siempre son iguales. `unsafe.Sizeof` es una constante en Go, así que la cuenta no se repite cuando el programa funciona.

| Petición | Número | Estructura |
| --- | --- | --- |
| `GETRESOURCES` | `0xC04064A0` | `recursosDRM` |
| `GETCRTC` | `0xC06864A1` | `estadoCRTC` |
| `SETCRTC` | `0xC06864A2` | `estadoCRTC` |
| `GETENCODER` | `0xC01464A6` | `infoCodificador` |
| `GETCONNECTOR` | `0xC05064A7` | `infoConector` |
| `PAGE_FLIP` | `0xC01864B0` | `cambioImagen` |
| `CREATE_DUMB` | `0xC02064B2` | `memoriaNueva` |
| `MAP_DUMB` | `0xC01064B3` | `memoriaMapa` |
| `ADDFB2` | `0xC06864B8` | `imagenNueva` |
| `GETFB2` | `0xC06864CE` | `imagenNueva` |
| `GEM_CLOSE` | `0x40086409` | `memoriaCierre` |
| `DROP_MASTER` | `0x641F` | Ninguna |

`SETCRTC` y `PAGE_FLIP` cambian la pantalla, y el kernel solo se las permite al *master*, el programa que la controla. `GETFB2` funciona para cualquiera, pero solo da acceso a la memoria al *master* o a `root`.

### Otras constantes

| Constante | Valor | Uso |
| --- | --- | --- |
| `conectorCompuesto` | 5 | Reconocer el conector de vídeo compuesto |
| `modoEntrelazado` | `1 << 4` | Bit de `modoVideo.Marcas` que indica una señal entrelazada |
| `avisarCambio` | 1 | Pedir en `PAGE_FLIP` un aviso cuando se haga el cambio |
| `eventoCambio` | 2 | Tipo de ese aviso |

## 4. Los formatos de color

DRM identifica cada formato con cuatro letras guardadas en un `uint32`. La primera ocupa el byte bajo, así que en hexadecimal se leen de derecha a izquierda:

```text
0x36314752  ─►  36  31  47  52
                '6' '1' 'G' 'R'  ─►  "RG16"
```

| Constante | Letras | Dónde aparece |
| --- | --- | --- |
| `formatoRGB565` | `RG16` | La consola |
| `formatoXRGB8888` | `XR24` | Las imágenes que crea `Abrir` |
| `formatoARGB8888` | `AR24` | Programas que usan transparencia |

`XR24` ocupa 32 bits por píxel. El 24 cuenta solo los de color, y la `X` indica que los otros 8 no se usan.

El mapa `colores` traduce ese número a un `Formato`, con los bits que ocupa cada color. Es lo que usan `Extraer` y `Empaquetar`, de [formato.go](../internal/drm/formato.go), explicados en [Formato de los píxeles](framebuffer.md#5-formato-de-los-píxeles). El ancho, el alto y los bytes por línea no están en la tabla, porque dependen de cada imagen y se rellenan después. El mapa devuelve una copia, así que rellenarla no cambia la tabla.

`Lector` rechaza los formatos que no aparecen en `colores`. Para admitir otro formato RGB hay que añadir su número y sus bits.

## 5. Las estructuras

Tienen los mismos campos, en el mismo orden y con los mismos tamaños que las de C. Los campos llamados `_` son huecos o valores que el programa no usa. Go los deja a cero, que es lo que espera el kernel.

| Estructura | En C | Bytes | Se envía | Se recibe |
| --- | --- | --- | --- | --- |
| `recursosDRM` | `drm_mode_card_res` | 64 | Dónde guardar las listas | Los CRTC y los conectores |
| `modoVideo` | `drm_mode_modeinfo` | 68 | Va dentro de otras | Tamaño y tiempos de la señal |
| `infoConector` | `drm_mode_get_connector` | 80 | El conector y dónde guardar las listas | Su tipo, modos y codificadores |
| `infoCodificador` | `drm_mode_get_encoder` | 20 | El codificador | Los CRTC que puede usar |
| `estadoCRTC` | `drm_mode_crtc` | 104 | El CRTC y, en `SETCRTC`, qué mostrar | En `GETCRTC`, lo que se ve |
| `memoriaNueva` | `drm_mode_create_dumb` | 32 | Ancho, alto y bits por píxel | La memoria, `BytesLinea` y `Tamano` |
| `memoriaMapa` | `drm_mode_map_dumb` | 16 | La memoria | La posición para `mmap` |
| `memoriaCierre` | `drm_gem_close` | 8 | La memoria | Nada |
| `imagenNueva` | `drm_mode_fb_cmd2` | 104 | En `ADDFB2`, memoria y formato. En `GETFB2`, la imagen | Al revés |
| `cambioImagen` | `drm_mode_crtc_page_flip` | 24 | El CRTC y la imagen nueva | Un aviso, aparte |

### `modoVideo`: los tiempos de la señal

Un modo cuenta también la parte de la señal que no se ve, en la que el haz de la CRT vuelve al principio. Por eso `TotalH` es mayor que `Ancho` y `TotalV` mayor que `Alto`. En PAL:

```text
Reloj   13500      13,5 millones de píxeles por segundo
TotalH    864      720 visibles
TotalV    625      576 visibles

13 500 000 / (864 × 625) = 25 imágenes por segundo = 50 campos
```

`elegirModo` usa `TotalH` para distinguir PAL, con 864, de NTSC, con 858.

### `infoCodificador`: un bit por CRTC

`CRTCsPosibles` no contiene identificadores. Cada bit corresponde a una posición de la lista de CRTC que devolvió `GETRESOURCES`. Con el valor `0b0110`, por ejemplo, sirven el segundo y el tercero.

### `memoriaNueva`: el kernel decide el tamaño

`BytesLinea` y `Tamano` los elige el kernel, que puede añadir relleno. Para 720 píxeles de 32 bits, `BytesLinea` es como mínimo 2880. Hay que usar siempre el valor recibido.

### `memoriaMapa`: una posición que no es real

La tarjeta es un solo fichero con muchas memorias. `Posicion` no indica un lugar dentro de él: es un número que permite a `mmap` saber cuál de ellas se quiere.

### `imagenNueva`: cuatro memorias y un hueco

Algunos formatos de vídeo separan el brillo y el color en varias memorias, y por eso cada dato es una lista de cuatro. En RGB solo se usa la primera.

`Posiciones` termina en el byte 68, pero `Modificadores` empieza en el 72. Un `uint64` se coloca en una posición múltiplo de 8, tanto en C como en Go, y los 4 bytes intermedios quedan vacíos.

### `cambioImagen`: la respuesta llega después

`PAGE_FLIP` vuelve antes de que cambie la imagen. El aviso se lee de la propia tarjeta con `Read`, y es un `drm_event_vblank` de 32 bytes. No tiene estructura en `drm.go` porque `Mostrar` solo mira los 4 primeros, que indican el tipo.

`Dato` es un número libre que el kernel devuelve en el aviso, útil para distinguir varios cambios pendientes. Aquí no se usa, porque `Mostrar` espera a que termine cada uno.

## 6. Si una estructura está mal

El kernel no comprueba que los campos sean correctos, y **DRM tampoco da un error si el tamaño no coincide**. Lee el tamaño que va dentro del número, copia solo esos bytes y pone a cero lo que falte:

| Error | Qué ocurre |
| --- | --- |
| Falta un campo al final | La petición funciona, pero ese dato se pierde |
| Un campo tiene otro tamaño o está en otro orden | Los siguientes contienen valores equivocados |
| `modoVideo` es más pequeña de lo debido | El kernel escribe fuera de la lista de modos |

El último caso es el más grave. El tamaño del número es el de `infoConector`, no el de los modos de su lista. El kernel escribe 68 bytes por cada modo, sin saber cuánto ocupa en Go.

Por eso conviene comparar los tamaños con los de C al cambiar una estructura. Los de la tabla anterior corresponden a 64 bits, que es como se compila para la Pi. En 32 bits Go no deja el hueco de `imagenNueva`: ocuparía 100 bytes en vez de 104 y no coincidiría con la de C.

## 7. Listas: la función `direccion`

`GETRESOURCES` y `GETCONNECTOR` devuelven listas de longitud variable. La estructura no las contiene: lleva la dirección donde el kernel debe escribirlas, en un campo `uint64`. `SETCRTC` hace lo mismo para enviar la lista de conectores.

Cada lista se pide dos veces:

1. Con la dirección a cero. El kernel solo responde cuántos elementos hay.
2. Con una lista de ese tamaño ya creada. El kernel la rellena.

```go
crtcs := make([]uint32, total.NumCRTCs)

var fijador runtime.Pinner
defer fijador.Unpin()
listas := recursosDRM{
  CRTCs:    direccion(&fijador, crtcs),
  NumCRTCs: total.NumCRTCs,
}
```

`direccion` hace tres cosas:

1. **Devuelve 0 si la lista está vacía.** No hay un primer elemento del que obtener la dirección, y `&lista[0]` detendría el programa.
2. **Fija la lista** con `Pin`. Para Go, un `uint64` es un número cualquiera. No sabe que apunta a memoria, y podría mover o liberar la lista antes de que el kernel escriba en ella.
3. **Convierte la dirección** en un número, pasando por `unsafe.Pointer` y `uintptr`. Go no permite hacerlo directamente.

La lista queda fijada hasta llamar a `Unpin`, que debe hacerse después del `ioctl`. Con `defer` ocurre al salir de la función, aunque haya un error. Si se olvida, Go detiene el programa cuando el recolector de basura lo detecta.

`[T any]` permite usar la misma función con listas de identificadores (`[]uint32`) y de modos (`[]modoVideo`).

## Fuentes

- [Números y estructura de avisos: `drm/drm.h`](https://github.com/raspberrypi/linux/blob/rpi-6.12.y/include/uapi/drm/drm.h)
- [Estructuras: `drm/drm_mode.h`](https://github.com/raspberrypi/linux/blob/rpi-6.12.y/include/uapi/drm/drm_mode.h)
- [Formatos de color: `drm/drm_fourcc.h`](https://github.com/raspberrypi/linux/blob/rpi-6.12.y/include/uapi/drm/drm_fourcc.h)
- [Cómo usa el kernel el tamaño: `drm_ioctl.c`](https://github.com/raspberrypi/linux/blob/rpi-6.12.y/drivers/gpu/drm/drm_ioctl.c)
- [Cómo se forman los números de `ioctl`](https://docs.kernel.org/userspace-api/ioctl/ioctl-number.html)
- [`runtime.Pinner`](https://pkg.go.dev/runtime#Pinner)
- [`unsafe.Sizeof`](https://pkg.go.dev/unsafe#Sizeof)
