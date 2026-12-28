// Package funds keeps the month-by-month history of well-known funds, so the
// web can answer "what if I had invested in this one in March?".
package funds

// Fund is one investment the history page follows. The description is shown
// to a person who is learning, so it says what you own, not how it trades.
type Fund struct {
	Ticker      string `json:"ticker"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Description string `json:"description"`
}

// FXTicker is the exchange rate used to value the funds in euros: dollars per euro.
const FXTicker = "EURUSD"

// Benchmark is the fund the others are compared with.
const Benchmark = "SPY"

// Catalog lists the funds in display order.
var Catalog = []Fund{
	{"SPY", "S&P 500", "Acciones", "Las 500 empresas más grandes de Estados Unidos"},
	{"QQQ", "Nasdaq 100", "Acciones", "Las 100 mayores del Nasdaq, con mucho peso de tecnología"},
	{"IWM", "Russell 2000", "Acciones", "Empresas pequeñas de Estados Unidos"},
	{"VT", "Mundo entero", "Acciones", "Acciones de todo el mundo, desarrollado y emergente"},
	{"VGK", "Europa", "Acciones", "Las principales empresas europeas"},
	{"EEM", "Emergentes", "Acciones", "China, India, Brasil, Corea y otros países emergentes"},
	{"SMH", "Semiconductores", "Sectores", "Fabricantes de chips como Nvidia o TSMC"},
	{"XLE", "Energía", "Sectores", "Petroleras y energéticas de Estados Unidos"},
	{"XLF", "Bancos y finanzas", "Sectores", "Bancos y aseguradoras de Estados Unidos"},
	{"XLV", "Salud", "Sectores", "Farmacéuticas y salud de Estados Unidos"},
	{"VNQ", "Inmobiliario", "Sectores", "Empresas dueñas de inmuebles en alquiler"},
	{"SHY", "Bonos a corto plazo", "Bonos", "Deuda del Tesoro de Estados Unidos de 1 a 3 años"},
	{"TLT", "Bonos a largo plazo", "Bonos", "Deuda del Tesoro de Estados Unidos a más de 20 años"},
	{"GLD", "Oro", "Materias primas", "Oro físico"},
	{"SLV", "Plata", "Materias primas", "Plata física"},
	{"USO", "Petróleo", "Materias primas", "Petróleo crudo, a través de futuros"},
	{"UUP", "Dólar", "Monedas", "El dólar frente a otras monedas principales"},
	{"IBIT", "Bitcoin", "Monedas", "Bitcoin al contado"},
}
