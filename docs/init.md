# Raspberry Pi 4

Este documento indica la instalación de sistema operativo y prueba de video en CRT

OS: **Raspberry Pi OS Lite (64-bit)**.

## 1. Escritura del sistema operativo (on your computer)

1. Instalar [Raspberry Pi Imager](https://www.raspberrypi.com/software/) e introducir la tarjeta SD en el equipo.
2. **Device:** Raspberry Pi 4.
3. **OS:** Raspberry Pi OS (other), escoger Raspberry Pi OS Lite (64-bit).
4. **Storage:** the 32 GB card. Todo el contenido será borrado.
5. **Customisation:**
   - Hostname: `AlePi`
   - Localisation: Madrid
   - User: alepi
   - Wi-Fi: *credeciales de la wifi de casa*
   - Acceso remoto: Habilitar **Enable SSH**, con autentificación mediante clave SSH.
6. Seleccionar **Write** y esperar.

## 2. Inizializar la Pi y conectarse

1. Insertar la SD con la Pi desconectada. Después conectar la PSU a la Pi y esperar unos minutos.
2. Desde un equipo en tu red local, conectarse desde el cliente SSH:

```bash
ssh alepi@192.168.1.X
```

## 3. Acutalización de Pi y activación de salida de video

Para la actualización se ejecutan los siguientes comandos, uno a uno.

### Actualización del sistema

```bash
sudo apt update && sudo apt full-upgrade -y
```

### Activación de video compuesto

Este comando deshabilita las salida HDMI

```bash
sudo raspi-config nonint do_composite 0
```

Configuracion de imagen al formato PAL. En el caso de que ya esté activado no cambia nada

```bash
grep -q 'video=Composite-1' /boot/firmware/cmdline.txt || sudo sed -i '1s/$/ video=Composite-1:720x576@50ie,tv_mode=PAL/' /boot/firmware/cmdline.txt
```

Se puede comprobar que la configuración es valida accediendo al fichero. Deberá tener una entrada `video=Composite-1...` al final:

```bash
cat /boot/firmware/cmdline.txt
```

Reincio:

```bash
sudo reboot
```

## 4. Prueba de imagen en la CRT

1. Conectar el adaptador de 3.5 mm a RCA hembra al conector jack del Pi 3.5 mm.
2. Conectar el cable euroconector a la CRT y configurar la salida de video a AV.
3. Asegurarse que la entrada amarilla de entrada en la correcta en el adaptador
4. Debería aparecer un cuadro blanco con una pantalla de login

## Posibles fallos

| Problem | Try |
| --- | --- |
| `192.168.1.X` no es es encontrada o TimeOut | Esperar unos minutos, actualizar la IP de la Pi desde la página de administración del router `192.168.1.1` o `192.168.0.1`. Se puede también asignarle una IP privada estatica sin hacer uso del DHCP |
| El Pi no aparece en la red local | Comprueba la fuerza de la señal wifi y si sigue fallando haría falta comprobar que los credenciales escritos dentro de la SD son correctos |

## Fuentes

- [Getting started](https://www.raspberrypi.com/documentation/computers/getting-started.html)
- [Composite video settings](https://www.raspberrypi.com/documentation/computers/config_txt.html)
