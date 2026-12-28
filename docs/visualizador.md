# El visualizador

El programa principal del proyecto está en la raíz del repositorio. De momento no usa audio: muestra un fondo negro con una rejilla gris y, encima, una columna de 8 bloques de color cian que se llena desde abajo y se vacía desde arriba.

| Fichero | Qué hace |
| --- | --- |
| [main.go](../main.go) | Abre la pantalla, repite el bucle de dibujo y la cierra |
| [fondo.go](../fondo.go) | Dibuja el fondo |
| [visualizador.go](../visualizador.go) | Dibuja los bloques y decide cuántos se encienden |
| [internal/drm](../internal/drm) | Lleva la imagen a la CRT. Se explica en [Dibujar con DRM/KMS](framebuffer.md#9-dibujar-con-drmkms) |

## Uso del programa

En PowerShell, desde la raíz del repositorio, compilar y copiar a la Pi:

```powershell
$env:GOOS = "linux"; $env:GOARCH = "arm64"
go build -o bin/crt-visualizer .
Remove-Item Env:GOOS, Env:GOARCH

scp bin/crt-visualizer alepi@192.168.1.X:
ssh -t alepi@192.168.1.X "chmod +x crt-visualizer && ./crt-visualizer"
```

No hace falta `sudo` si el usuario está en el grupo `video`. `Ctrl+C` cierra el programa y vuelve la consola.

Para verlo en el PC, arrancar el [visor](framebuffer.md#8-el-visor-ver-la-pantalla-desde-el-pc) desde otra terminal.

La rejilla tiene líneas cada 48 píxeles y la primera está a 24 del borde. Las que no se vean en la CRT indican cuánto recorta el televisor.

## Flujo del programa

```text
main ─► ejecutar ─► Abrir ─► dibujarFondo (una vez)
                                   │
     ┌─────────────────────────────┘
     ▼
  Lienzo ─► copiar el fondo ─► dibujarBloques ─► Mostrar ─┐
     ▲                                                    │
     └───────────────── 50 veces por segundo ─────────────┘
Ctrl+C ─► termina el cuadro ─► Cerrar ─► vuelve la consola
```

### 1. Carga, antes de `main`

Es igual que en el [visor](framebuffer.md#1-carga-antes-de-main): el kernel carga el binario, que es estático, y el runtime de Go se prepara y llama a `main`.

### 2. Arranque

1. **`main` llama a `ejecutar`** y, si devuelve un error, lo muestra y termina. Están separadas porque `log.Fatal` termina el programa sin pasar por los `defer`, y no se llamaría a `Cerrar`.
2. **Preparar `Ctrl+C`.** Por defecto, la señal `SIGINT` mata el proceso. `signal.NotifyContext` hace que solo marque `ctx` como terminado, y el bucle lo comprueba en cada vuelta. Lo mismo con `SIGTERM`, la que envía `kill`.
3. **Abrir la pantalla.** `drm.Abrir` crea las dos imágenes y deja la CRT en negro.
4. **Dibujar el fondo.** `dibujarFondo` pinta la rejilla en memoria normal. Se hace una sola vez, antes del bucle, porque el fondo no cambia.

### 3. Cada cuadro

1. `Lienzo` devuelve la imagen que no se está viendo.
2. `copy` pone el fondo encima de lo que tenía, que era el penúltimo cuadro. Son 1,6 MB. Así se borran también los bloques anteriores.
3. `bloquesEncendidos` convierte el número de cuadro en cuántos bloques se encienden: 0, 1, 2… hasta 8 y otra vez hasta 0. Cambia cada 10 cuadros (`cuadrosPorPaso`), es decir, cada 0,2 segundos, y el ciclo completo dura 3,2. Cuando haya audio, este número saldrá del sonido.
4. `dibujarBloques` pinta esos bloques directamente en el lienzo, empezando por el de abajo.
5. `Mostrar` cambia de imagen y espera a que se haya hecho. Es lo que marca el ritmo: un cuadro cada 20 ms.

Ningún bloque se borra uno a uno. Cada cuadro se dibuja entero desde cero, y un bloque desaparece porque en ese cuadro ya no se pinta.

### 4. Cierre

Con `Ctrl+C`, el bucle termina el cuadro que tiene a medias y `ejecutar` acaba. Entonces se ejecuta el `defer` con `Cerrar`, que devuelve la consola a la pantalla. Si `Mostrar` falla, se sale por el mismo camino.
