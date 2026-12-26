# El framebuffer

Este documento indica como se muestra y pinta la salida de video de la Pi

El framebuffer es la zona de memoria que contiene la imagen de la pantalla. Linux la ofrece como un fichero, `/dev/fb0`: escribir bytes en él cambia lo que se ve en la CRT y leerlos devuelve la imagen actual.

Los ejemplos usan una pantalla de 720x576 con 16 bits por píxel, que es lo esperado en la Pi con vídeo compuesto PAL. Los valores reales hay que preguntárselos siempre al kernel.

1. [De la memoria a la CRT](#1-de-la-memoria-a-la-crt)
2. [Consultar la pantalla desde la terminal](#2-consultar-la-pantalla-desde-la-terminal)
3. [Consultar la pantalla desde Go: ioctl](#3-consultar-la-pantalla-desde-go-ioctl)
4. [De coordenadas a bytes](#4-de-coordenadas-a-bytes)
5. [Formato de los píxeles](#5-formato-de-los-píxeles)
6. [Leer y escribir: read, write y mmap](#6-leer-y-escribir-read-write-y-mmap)
7. [Detalles que afectan a la imagen](#7-detalles-que-afectan-a-la-imagen)
8. [El visor: ver la pantalla desde el PC](#8-el-visor-ver-la-pantalla-desde-el-pc)
9. [Mostrar un PNG en la pantalla](#9-mostrar-un-png-en-la-pantalla)

## 1. De la memoria a la CRT

```text
programa en Go
   │  escribe bytes
   ▼
/dev/fb0  ──►  memoria del framebuffer
                  │  el hardware la lee sin parar, línea a línea
                  ▼
               salida de vídeo compuesto (PAL)  ──►  CRT
```

El programa no envía imágenes al televisor. Solo cambia la memoria, y el hardware de vídeo la recorre continuamente para generar la señal. Por eso lo dibujado sigue en pantalla aunque el programa termine, hasta que algo escriba encima.

El sistema gráfico actual de Linux se llama DRM/KMS, y en la Pi lo gestiona el controlador `vc4`. `/dev/fb0` es una interfaz más antigua que DRM mantiene por compatibilidad. Es más limitada, pero basta con abrir un fichero para usarla.

## 2. Consultar la pantalla desde la terminal

En la Pi, por SSH:

```bash
cat /proc/fb
cat /sys/class/graphics/fb0/virtual_size
cat /sys/class/graphics/fb0/bits_per_pixel
cat /sys/class/graphics/fb0/stride
```

| Fichero | Qué indica | Valor esperado |
| --- | --- | --- |
| `/proc/fb` | Los framebuffers que hay y su controlador | `0 vc4drmfb` |
| `virtual_size` | Ancho y alto en píxeles | `720,576` |
| `bits_per_pixel` | Bits que ocupa cada píxel | `16` |
| `stride` | Bytes que ocupa cada línea | `1440` |

Una primera prueba sin programar nada es llenar la pantalla de ruido:

```bash
head -c 829440 /dev/urandom > /dev/fb0
```

829440 son 1440 bytes por línea × 576 líneas. Para escribir sin `sudo`, el usuario tiene que estar en el grupo `video`, que se comprueba con `id`.

## 3. Consultar la pantalla desde Go: ioctl

Con `read` y `write` se accede a los píxeles, pero no a datos como el ancho o el formato. Para eso existe `ioctl`, una llamada al sistema para operaciones propias de cada dispositivo. Recibe tres valores:

1. El descriptor del fichero abierto.
2. Un número que identifica la petición.
3. La dirección de una estructura, que el kernel rellena con la respuesta.

| Petición | Número | Estructura en C | Tamaño |
| --- | --- | --- | --- |
| `FBIOGET_VSCREENINFO` | `0x4600` | `fb_var_screeninfo` | 160 bytes |
| `FBIOGET_FSCREENINFO` | `0x4602` | `fb_fix_screeninfo` | 80 bytes en arm64 |

La biblioteca estándar no tiene una función para esto, así que se llama directamente al kernel:

```go
func ioctl(f *os.File, peticion uintptr, destino unsafe.Pointer) error {
  _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), peticion, uintptr(destino))
  if errno != 0 {
    return errno
  }
  return nil
}
```

- **`syscall.Syscall`** coloca los valores en los registros del procesador y pasa el control al kernel.
- **`unsafe.Pointer`** es necesario porque el kernel recibe una dirección de memoria, no un tipo de Go.
- **`uintptr(destino)`** se escribe dentro de la propia llamada a propósito. Un `uintptr` es un simple número para Go, y si se guardara antes en una variable, la memoria podría moverse o liberarse. En esta posición, Go garantiza que sigue siendo válida.

### Las estructuras

El kernel no sabe nada de Go. Escribe los bytes en posiciones fijas, así que la estructura de Go debe tener los mismos campos, en el mismo orden y con los mismos tamaños que la de C.

De `fb_var_screeninfo`, lo que puede cambiar mientras se usa:

| Posición | Campo en C | Significado |
| --- | --- | --- |
| 0 y 4 | `xres`, `yres` | Tamaño visible en píxeles |
| 8 y 12 | `xres_virtual`, `yres_virtual` | Tamaño de la memoria, que puede ser mayor |
| 16 y 20 | `xoffset`, `yoffset` | Qué parte de esa memoria se está viendo |
| 24 | `bits_per_pixel` | Bits por píxel |
| 32, 44 y 56 | `red`, `green`, `blue` | Qué bits ocupa cada color |

De `fb_fix_screeninfo`, lo que depende del hardware:

| Posición | Campo en C | Significado |
| --- | --- | --- |
| 24 | `smem_len` | Tamaño total de la memoria en bytes |
| 48 | `line_length` | Bytes por línea (*stride*) |

Dos errores habituales:

- **Declarar solo los campos que interesan.** El kernel escribe siempre la estructura completa. Si la de Go es más pequeña, sobrescribe la memoria que haya detrás.
- **Olvidar los huecos.** C deja bytes vacíos para que cada campo quede en una posición múltiplo de su tamaño. `line_length` está en la posición 48 y no en la 46 por ese motivo. Go coloca los campos igual en arm64, siempre que los tipos coincidan: `__u32` es `uint32`, `__u16` es `uint16` y `unsigned long` es `uintptr`.

Las declaraciones completas están en [framebuffer.go](../internal/framebuffer/framebuffer.go). Ese paquete reúne lo que necesita cualquier programa del proyecto que use la pantalla. Su función `Consultar` hace las dos peticiones y devuelve un `Formato` con el tamaño, los bytes por línea y los bits de cada color. Go solo permite importar lo que hay en `internal/` desde este mismo proyecto.

## 4. De coordenadas a bytes

La memoria es una sola tira de bytes: primero la línea de arriba entera, de izquierda a derecha, después la siguiente, y así hasta abajo. La posición de un píxel es:

```text
posición = (yoffset + y) × line_length + (xoffset + x) × (bits_per_pixel / 8)
```

Con `xoffset` e `yoffset` a 0, el píxel `x = 100`, `y = 50` está en:

```text
50 × 1440 + 100 × 2 = 72200
```

Hay que usar `line_length` y no `ancho × bytes por píxel`. Algunos controladores añaden relleno al final de cada línea para que su tamaño sea múltiplo de cierto número:

```text
│◄───── 720 píxeles visibles ─────►│◄ relleno ►│
│◄─────────────── line_length ────────────────►│
```

En 720x576 con 16 bits lo normal es que coincidan (720 × 2 = 1440). Si en otro modo no coinciden y se ignora el relleno, la imagen sale inclinada, porque cada línea empieza un poco más desplazada que la anterior.

## 5. Formato de los píxeles

### 16 bits: RGB565

El controlador de la Pi pide 16 bits por píxel de forma predeterminada. Los tres colores se reparten esos bits:

```text
bit   15 14 13 12 11 │ 10  9  8  7  6  5 │  4  3  2  1  0
           rojo      │       verde       │      azul
          5 bits     │       6 bits      │     5 bits
```

El verde tiene un bit más porque el ojo distingue mejor sus tonos.

Para crear un píxel, se reduce cada color de 8 bits y se coloca en su sitio:

```go
pixel := uint16(r>>3)<<11 | uint16(g>>2)<<5 | uint16(b>>3)
```

Por ejemplo, el naranja `(255, 128, 0)`:

| Color | 8 bits | Reducido | Desplazado |
| --- | --- | --- | --- |
| Rojo | 255 | 31 | `0xF800` |
| Verde | 128 | 32 | `0x0400` |
| Azul | 0 | 0 | `0x0000` |
| **Píxel** | | | **`0xFC00`** |

El procesador de la Pi guarda primero el byte menos significativo (*little endian*). En memoria, `0xFC00` aparece como `00 FC`.

Para recorrer el camino inverso no basta con desplazar los bits: el rojo máximo es 31 y tiene que volver a ser 255. Se escala con una regla de tres:

```text
rojo  = 31 × 255 / 31 = 255
verde = 32 × 255 / 63 = 129
```

El verde vuelve como 129 y no como 128. Al reducir los bits se pierde precisión, y en degradados suaves puede verse como franjas.

### 32 bits: XRGB8888

Otros sistemas usan 8 bits por color y 8 sin usar. En memoria, cada píxel son cuatro bytes en el orden azul, verde, rojo y relleno.

### Código que sirve para cualquier formato

Los campos `red`, `green` y `blue` indican en qué bit empieza cada color (`offset`) y cuántos ocupa (`length`). Con ellos no hace falta suponer el formato:

```go
maximo := uint32(1)<<longitud - 1
valor := (pixel >> desplazamiento & maximo) * 255 / maximo
```

Para dibujar se hace lo contrario con cada color, y los tres resultados se juntan con `|`:

```go
bits := (uint32(valor)*maximo + 127) / 255 << desplazamiento
```

Sumar 127, la mitad de 255, hace que la división redondee al valor más cercano. La versión con `>>` de RGB565 trunca, así que en algunos tonos el resultado puede variar en un nivel.

En el código son los métodos `Extraer` y `Empaquetar` de `Campo`, en [framebuffer.go](../internal/framebuffer/framebuffer.go).

| Formato | Rojo | Verde | Azul |
| --- | --- | --- | --- |
| RGB565 | bit 11, 5 bits | bit 5, 6 bits | bit 0, 5 bits |
| XRGB8888 | bit 16, 8 bits | bit 8, 8 bits | bit 0, 8 bits |

## 6. Leer y escribir: read, write y mmap

### read y write

Tratan `/dev/fb0` como un fichero normal. Cada llamada copia un bloque de bytes entre la memoria del programa y la de la pantalla:

```go
fb.ReadAt(datos, posicion)
fb.WriteAt(datos, posicion)
```

### mmap

Hace que la memoria de la pantalla aparezca dentro del programa como un `[]byte`. Desde ese momento, dibujar es asignar valores, sin más llamadas al sistema:

```go
mem, err := syscall.Mmap(int(fb.Fd()), 0, bytesLinea*alto,
  syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
if err != nil {
  return err
}
defer syscall.Munmap(mem)

// Un píxel naranja en x = 100, y = 50.
binary.LittleEndian.PutUint16(mem[50*bytesLinea+100*2:], 0xFC00)
```

`MAP_SHARED` es imprescindible: con `MAP_PRIVATE` los cambios se quedarían en una copia del programa y no llegarían a la pantalla.

### Cuál usar

| Tarea | Opción | Motivo |
| --- | --- | --- |
| Dibujar zonas sueltas | `mmap` | Solo se tocan los bytes que cambian |
| Mostrar un cuadro completo ya preparado | `mmap` con `copy`, o `write` | Se copia todo seguido |
| Leer la pantalla | `read` | Ver la explicación siguiente |

La memoria de vídeo no se guarda en la caché del procesador, porque el hardware de vídeo tiene que ver los cambios enseguida. Las escrituras seguidas se agrupan y van rápido, pero cada lectura espera a la RAM. Leer píxel a píxel sobre `mmap` es lento. Con `read`, el kernel lo copia todo de una vez a memoria normal, y a partir de ahí se trabaja con la copia.

Por el mismo motivo, si un dibujo necesita leer lo que ya hay en pantalla (transparencias, por ejemplo), conviene prepararlo en un `[]byte` normal y copiarlo al final.

## 7. Detalles que afectan a la imagen

- **Imagen a medias.** El hardware lee la memoria mientras el programa dibuja, y puede mostrar una parte nueva y otra antigua (*tearing*). Preparar el cuadro en memoria normal y copiarlo de una vez lo reduce mucho.
- **Doble búfer.** Si `yres_virtual` es al menos el doble de `yres`, caben dos imágenes: se dibuja en la oculta y se cambia `yoffset` para mostrarla. Lo habitual en la Pi es que ambos valores sean iguales y no haya espacio para la segunda.
- **Entrelazado.** PAL muestra 50 campos por segundo, alternando las líneas pares y las impares. Una línea horizontal de un solo píxel aparece en uno de cada dos campos y parpadea a 25 Hz. Con dos píxeles o más de grosor se nota mucho menos.
- **Bordes recortados.** Los televisores CRT ocultan parte de los bordes (*overscan*). Conviene dejar un margen sin nada importante.
- **Píxeles no cuadrados.** 720x576 se muestra en una pantalla 4:3, así que cada píxel es algo más ancho que alto. Un cuadrado de 100x100 píxeles se ve ligeramente apaisado.
- **La consola usa la misma pantalla.** El texto y el cursor parpadeante de la terminal se dibujan también en `/dev/fb0`, encima de lo que haya. El cursor se oculta con el primer comando y se recupera con el segundo:

```bash
printf '\033[?25l' | sudo tee /dev/tty1 > /dev/null
printf '\033[?25h' | sudo tee /dev/tty1 > /dev/null
```

## 8. El visor: ver la pantalla desde el PC

[tools/visor](../tools/visor) lee el framebuffer de la Pi y lo muestra en el navegador del PC. La imagen se actualiza sola cada vez que cambia la pantalla.

```text
Pi:  /dev/fb0 ─► copia (read) ─► ¿ha cambiado? ─► RGB ─► PNG
                                                          │  túnel SSH
PC:  navegador en http://127.0.0.1:8080  ◄────────────────┘
```

### Uso del programa

En PowerShell, desde la raíz del repositorio, compilar y copiar a la Pi:

```powershell
$env:GOOS = "linux"; $env:GOARCH = "arm64"
go build -o bin/visor ./tools/visor
Remove-Item Env:GOOS, Env:GOARCH

scp bin/visor alepi@192.168.1.X:
```

Arrancarlo y abrir el túnel con el mismo comando:

```powershell
ssh -t -L 8080:127.0.0.1:8080 alepi@192.168.1.X "chmod +x visor && ./visor"
```

Abrir <http://127.0.0.1:8080> en el PC y ejecutar las pruebas desde otra terminal. `Ctrl+C` cierra el visor y el túnel.

Para guardar una captura, pulsar con el botón derecho sobre la imagen. El fichero tiene los píxeles originales (720x576), aunque la página la muestre en 4:3.

### Flujo del programa

```text
./visor ─► Linux lo carga ─► arranca el runtime de Go ─► main()
                                                          ├─ abre /dev/fb0
                                                          ├─ hace una captura de prueba
                                                          └─ espera en 127.0.0.1:8080
                                                                ├─ GET /        ─► página HTML
                                                                └─ GET /cuadro  ─► siguiente PNG (se repite)
```

#### 1. Carga, antes de `main`

1. La terminal de SSH pide al kernel que ejecute el fichero. El kernel lo asigna a memoria y va leyendo sus partes de la tarjeta SD a medida que hacen falta.
2. El binario es estático: no necesita bibliotecas compartidas ni tener Go instalado en la Pi.
3. El runtime de Go, incluido en el binario, prepara la memoria, el recolector de basura y el planificador de goroutines. Después llama a `main`.

`index.html` no se abre en ningún momento. El compilador lo copió dentro del binario (`go:embed`), y la variable `pagina` ya apunta a sus bytes.

#### 2. Arranque en `main`

1. **Abrir la pantalla.** `os.Open("/dev/fb0")` no lee ningún píxel. Solo obtiene del kernel un descriptor de fichero de solo lectura.
2. **Definir `leer`.** Es una función que recuerda el fichero abierto. Así el código web puede pedir una captura sin saber de dónde sale.
3. **Hacer una captura de prueba.** Si la pantalla no se puede leer, el programa termina aquí con un error. Si se puede, muestra su formato.
4. **Iniciar el servidor.** `http.ListenAndServe` no devuelve el control, así que `main` se queda en esa línea hasta que se cierra el programa.

#### 3. Peticiones del navegador

Desde aquí todo ocurre a petición del navegador. Go atiende cada conexión en su propia goroutine.

La página se carga una vez desde `/`. Después, su JavaScript pide `/cuadro` una y otra vez, e indica en `visto` la suma CRC-32 de la imagen que ya tiene. Para cada petición, `enviarCuadro` hace lo siguiente:

1. **Capturar.** `capturar` obtiene el formato con `framebuffer.Consultar`, que hace dos `ioctl`, y copia la pantalla a memoria normal con una lectura.
2. **Comparar.** Calcula la suma CRC-32 de los bytes copiados.
3. **Si ha cambiado,** convierte los píxeles a RGB, envía el PNG y termina. El navegador lo muestra y vuelve a pedir.
4. **Si no ha cambiado,** espera 40 ms y captura de nuevo. A los 10 segundos responde sin imagen, para confirmar que la conexión sigue viva, y el navegador vuelve a pedir.

La primera petición lleva `visto` vacío y por eso recibe una imagen enseguida. No se crea ningún PNG mientras la pantalla está quieta, ni se captura nada si no hay un navegador conectado.

#### 4. Cierre

`Ctrl+C` termina el proceso al momento, y el kernel cierra `/dev/fb0` y libera el puerto. El `defer fb.Close()` de `main` no llega a ejecutarse, porque tanto `Ctrl+C` como `log.Fatal` se lo saltan. Aquí no importa: el kernel cierra siempre los ficheros de un proceso cuando termina.

### Por qué hace falta el túnel

El visor solo escucha en `127.0.0.1`, es decir, dentro de la propia Pi. La opción `-L` de SSH lleva el puerto 8080 del PC hasta ahí, de modo que nadie más en la red puede ver la pantalla.

### Qué no muestra

- **La señal real.** Enseña lo que hay en memoria, no lo que sale por el cable. El color PAL, el entrelazado, los bordes recortados y los fallos de conexión solo se ven en la CRT.
- **Todos los cuadros.** En una animación rápida se salta algunos, y alguna captura puede salir a medias.
- **Programas que usan DRM directamente** (`/dev/dri/card0`), porque no pasan por `/dev/fb0`.

Con animaciones continuas, crear los PNG ocupa procesador en la Pi. Para medir la velocidad de un programa, es mejor cerrar el visor.

### Posibles fallos

| Problema | Solución |
| --- | --- |
| `open /dev/fb0: no such file or directory` | La Pi no tiene ninguna pantalla activa. Revisar el vídeo compuesto en [init.md](init.md) |
| `open /dev/fb0: permission denied` | Añadir el usuario al grupo con `sudo usermod -aG video alepi` y volver a conectarse |
| `bind: address already in use` en la Pi | Ya hay otro visor abierto. Cerrarlo con `pkill visor` |
| `bind [127.0.0.1]:8080` en el PC | El puerto está ocupado en Windows. Usar `-L 8081:127.0.0.1:8080` y abrir el 8081 |
| `scp` falla al copiar encima | El visor sigue en marcha. Cerrarlo antes de copiar |
| `cannot execute binary file` | Se compiló sin `GOOS` y `GOARCH` |

## 9. Mostrar un PNG en la pantalla

[tools/png-a-fb.ps1](../tools/png-a-fb.ps1) convierte un PNG del PC en los bytes exactos que espera `/dev/fb0`. Sirve para probar la pantalla sin escribir un programa.

### Uso de script Powershell

En PowerShell, desde la raíz del repositorio:

```powershell
./tools/png-a-fb.ps1 C:\ruta\foto.png
scp C:\ruta\foto.fb alepi@192.168.1.X:
ssh alepi@192.168.1.X "cat foto.fb > /dev/fb0"
```

El fichero `.fb` no tiene cabecera, solo píxeles. Por eso únicamente se ve bien si coincide con el formato de la pantalla. Si `bits_per_pixel` es 32 en la Pi, hay que añadir `-Bits 32`. Para otro tamaño están `-Ancho` y `-Alto`.

### Flujo del script Powershell

```text
foto.png ─► abrir ─► calcular tamaño ─► dibujar en RGB565 ─► copiar bytes ─► foto.fb
```

1. **Carga.** PowerShell lee el script y carga `System.Drawing`, la biblioteca de imágenes de Windows. No se compila nada.
2. **Preparación.** Abre el PNG y crea en memoria una imagen negra de 720x576 que ya usa el formato de la pantalla.
3. **Tamaño.** Calcula el mayor tamaño que cabe sin deformar la imagen, teniendo en cuenta que los píxeles PAL no son cuadrados. Lo que sobra queda en negro.
4. **Dibujo.** Copia el PNG sobre la imagen negra. Windows convierte los colores a RGB565.
5. **Bytes.** `LockBits` da acceso a la memoria de esa imagen, que se copia tal cual al fichero `.fb`.
6. **Cierre.** Muestra el número de bytes y termina. Para 720x576 con 16 bits deben ser 829440.

En la Pi, `cat` lee el fichero y lo escribe en `/dev/fb0` desde el primer píxel. La imagen se queda en pantalla hasta que algo escriba encima, como el texto de la consola.

## Fuentes

- [Documentación del framebuffer en el kernel](https://docs.kernel.org/fb/framebuffer.html)
- [Definición de las estructuras: `linux/fb.h`](https://github.com/torvalds/linux/blob/v6.12/include/uapi/linux/fb.h)
- [Controlador `vc4` del kernel de la Raspberry Pi](https://github.com/raspberrypi/linux/blob/rpi-6.12.y/drivers/gpu/drm/vc4/vc4_drv.c)
- [Reglas de `unsafe.Pointer` en Go](https://pkg.go.dev/unsafe#Pointer)
