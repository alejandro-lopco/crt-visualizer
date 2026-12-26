package drm

// Formato reúne lo necesario para interpretar los bytes de una imagen.
type Formato struct {
	Ancho, Alto       int
	BytesLinea        int
	BytesPixel        int
	Rojo, Verde, Azul Campo
}

// Campo indica qué bits del píxel ocupa un color.
type Campo struct {
	Desplazamiento uint32
	Longitud       uint32
}

// Extraer saca un color del píxel y lo lleva a la escala 0-255. En RGB565, por
// ejemplo, el rojo tiene 5 bits: su máximo, 31, tiene que acabar siendo 255.
func (b Campo) Extraer(pixel uint32) uint8 {
	maximo := uint32(1)<<b.Longitud - 1
	return uint8((pixel >> b.Desplazamiento & maximo) * 255 / maximo)
}

// Empaquetar es la operación inversa: lleva un color de 0-255 a los bits que
// ocupa en el píxel. Los tres colores se juntan con |. Sumar 127, la mitad de
// 255, hace que la división redondee al valor más cercano en vez de truncar.
func (b Campo) Empaquetar(valor uint8) uint32 {
	maximo := uint32(1)<<b.Longitud - 1
	return (uint32(valor)*maximo + 127) / 255 << b.Desplazamiento
}
