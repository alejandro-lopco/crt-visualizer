# crt-visualizer

Proyecto para mostrar imagen en un televisor CRT desde una Raspberry Pi 4, usando su salida de vídeo compuesto en PAL.

La Raspberry Pi funciona con Raspberry Pi OS Lite (64 bits), sin escritorio, y se controla por SSH desde otro ordenador.

## Hardware

- Raspberry Pi 4 con su fuente de alimentación USB-C
- Tarjeta microSD (32 GB)
- Adaptador de 3,5 mm a RCA compatible con la Raspberry Pi
- Interfaz USB Behringer UCA222
- Cable SCART (euroconector)
- Televisor CRT

## Pruebas

Cada prueba es un programa independiente dentro de `tests/`, con su explicación en `docs/`.

| Prueba | Qué hace |
| --- | --- |
| [square](docs/square.md) | Dibuja un rectángulo blanco sobre fondo negro en la CRT |
