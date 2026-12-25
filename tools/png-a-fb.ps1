# Convierte un PNG en los bytes que espera /dev/fb0.
# Uso: ./tools/png-a-fb.ps1 foto.png     (crea foto.fb en la misma carpeta)
param(
    [Parameter(Mandatory)] [string] $Png,
    [int] $Ancho = 720,
    [int] $Alto = 576,
    [ValidateSet(16, 32)] [int] $Bits = 16   # El valor de bits_per_pixel en la Pi
)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing

$ruta = Convert-Path -LiteralPath $Png
$salida = [IO.Path]::ChangeExtension($ruta, '.fb')
$formato = if ($Bits -eq 16) { 'Format16bppRgb565' } else { 'Format32bppRgb' }

$origen = [Drawing.Image]::FromFile($ruta)
$pantalla = [Drawing.Bitmap]::new($Ancho, $Alto, [Drawing.Imaging.PixelFormat]$formato)

# Se ajusta a una pantalla 4:3 de píxeles cuadrados y después se pasa el ancho a
# píxeles PAL, que son algo más anchos que altos.
$ancho43 = $Alto * 4 / 3
$escala = [Math]::Min($ancho43 / $origen.Width, $Alto / $origen.Height)
$w = [int]($origen.Width * $escala * $Ancho / $ancho43)
$h = [int]($origen.Height * $escala)

$g = [Drawing.Graphics]::FromImage($pantalla)
$g.Clear([Drawing.Color]::Black)
$g.InterpolationMode = 'HighQualityBicubic'
$g.PixelOffsetMode = 'HighQuality'
$g.DrawImage($origen, [int](($Ancho - $w) / 2), [int](($Alto - $h) / 2), $w, $h)
$g.Dispose()

# LockBits da acceso a la memoria de la imagen, ya en el formato de la pantalla.
$zona = [Drawing.Rectangle]::new(0, 0, $Ancho, $Alto)
$datos = $pantalla.LockBits($zona, 'ReadOnly', $pantalla.PixelFormat)
$bytes = [byte[]]::new($datos.Stride * $Alto)
[Runtime.InteropServices.Marshal]::Copy($datos.Scan0, $bytes, 0, $bytes.Length)
$pantalla.UnlockBits($datos)
$pantalla.Dispose()
$origen.Dispose()

[IO.File]::WriteAllBytes($salida, $bytes)
"$salida ($($bytes.Length) bytes, $($datos.Stride) por linea)"
