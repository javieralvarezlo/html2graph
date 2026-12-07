// Package gen genera el código fuente de un transformador de html2graph a
// partir de una configuración ya comprobada (genconfig.Config).
//
// Es el núcleo del generador de transformadores, que sigue el patrón tier
// generator de Herrington: una definición abstracta (la configuración) y
// unas plantillas producen código completo que no se edita a mano, sino que
// se regenera. Cada transformador es un paquete main con dos ficheros:
//
//   - rules_gen.go: el tipo Rules, que implementa rules.Rules con la
//     configuración incrustada como un switch de literales;
//   - main.go: un main mínimo que llama a cli.Run con esas reglas y el
//     nombre del transformador.
//
// Las plantillas (templates/*.go.tmpl) van embebidas en el programa. El
// resultado pasa siempre por go/format, de modo que el código generado está
// formateado como el escrito a mano, y es determinista: la misma
// configuración produce siempre los mismos bytes, sea cual sea el orden de
// sus categorías y etiquetas.
package gen

import (
	"bytes"
	"embed"
	"fmt"
	"go/format"
	"slices"
	"strconv"
	"strings"
	"text/template"
	"unicode/utf8"

	"github.com/javieralvarezlo/html2graph/internal/genconfig"
)

// Nombres de los ficheros generados dentro del directorio del transformador.
const (
	RulesFile = "rules_gen.go"
	MainFile  = "main.go"
)

// Anchura máxima orientativa de las líneas de comentario y de las listas de
// etiquetas, sin contar la sangría que añade go/format.
const lineWidth = 72

//go:embed templates/*.go.tmpl
var templateFS embed.FS

// templates son las plantillas de los dos ficheros, con las funciones
// auxiliares que usan. Una plantilla mal escrita es un fallo de
// programación y detiene el programa al arrancar.
var templates = template.Must(template.New("gen").Funcs(template.FuncMap{
	"comment":  comment,
	"caseList": caseList,
}).ParseFS(templateFS, "templates/*.go.tmpl"))

// data son los datos que reciben las plantillas, ya preparados: los nombres
// de las constantes de Go y las categorías ordenadas.
type data struct {
	Fichero     string // ruta de la configuración (config/tablas.json)
	Nombre      string // nombre del transformador (tablas)
	Programa    string // nombre del programa (munger-tablas)
	Descripcion string

	Grupos      []group // categorías con etiquetas, por nombre
	Otros       string  // constante de la acción de otros (rules.Flatten)
	OtrosNombre string  // su nombre en la configuración (aplanar)

	Atributos       string // constante del modo (rules.AttrsInNode)
	AtributosNombre string // su nombre en la configuración (en_nodo)
	Textos          bool
}

// group es una categoría en el switch generado: su nombre (para el
// comentario), sus etiquetas ordenadas y la constante de su acción.
type group struct {
	Nombre    string
	Etiquetas []string
	Accion    string
}

// Rules devuelve el contenido de rules_gen.go para la configuración c.
func Rules(c *genconfig.Config) ([]byte, error) {
	return render(templates.Lookup("rules_gen.go.tmpl"), newData(c))
}

// Main devuelve el contenido de main.go para la configuración c.
func Main(c *genconfig.Config) ([]byte, error) {
	return render(templates.Lookup("main.go.tmpl"), newData(c))
}

// newData prepara los datos de las plantillas. Para que la salida no
// dependa del orden del fichero, las categorías se ordenan por nombre y las
// etiquetas de cada una alfabéticamente; las categorías sin etiquetas no
// aparecen en el switch (un case vacío no es Go válido y no cambiaría nada).
func newData(c *genconfig.Config) data {
	d := data{
		Fichero:         c.Fichero,
		Nombre:          c.Nombre,
		Programa:        "munger-" + c.Nombre,
		Descripcion:     c.Descripcion,
		Otros:           "rules." + c.Otros.String(),
		OtrosNombre:     genconfig.ActionName(c.Otros),
		Atributos:       "rules." + c.Atributos.String(),
		AtributosNombre: genconfig.AttrModeName(c.Atributos),
		Textos:          c.Textos,
	}
	for _, cat := range c.Categorias {
		if len(cat.Etiquetas) == 0 {
			continue
		}
		d.Grupos = append(d.Grupos, group{
			Nombre:    cat.Nombre,
			Etiquetas: slices.Sorted(slices.Values(cat.Etiquetas)),
			Accion:    "rules." + cat.Accion.String(),
		})
	}
	slices.SortFunc(d.Grupos, func(a, b group) int { return strings.Compare(a.Nombre, b.Nombre) })

	return d
}

// render ejecuta la plantilla t con los datos d y formatea el resultado con
// go/format. Si el código generado no es Go válido, es un error del
// generador (de las plantillas, no de la configuración): el mensaje incluye
// el código generado con números de línea para poder depurarlo.
func render(t *template.Template, d any) ([]byte, error) {
	var buf bytes.Buffer
	if err := t.Execute(&buf, d); err != nil {
		return nil, fmt.Errorf("error del generador en la plantilla %s: %v", t.Name(), err)
	}

	src, err := format.Source(buf.Bytes())
	if err != nil {
		return nil, fmt.Errorf("error del generador: la plantilla %s no produce Go válido: %v\ncódigo generado:\n%s",
			t.Name(), err, numbered(buf.String()))
	}

	return src, nil
}

// numbered devuelve src con el número de cada línea delante, alineado a la
// derecha, como lo muestra un editor.
func numbered(src string) string {
	lines := strings.Split(strings.TrimSuffix(src, "\n"), "\n")
	width := len(strconv.Itoa(len(lines)))
	var b strings.Builder
	for i, line := range lines {
		fmt.Fprintf(&b, "%*d  %s\n", width, i+1, line)
	}

	return b.String()
}

// comment devuelve text como líneas de comentario de Go («// …»), partidas
// en palabras para que no pasen de lineWidth caracteres. Cada línea del
// texto es un párrafo: sus palabras (separadas por cualquier espacio
// Unicode) se reparten en líneas que empiezan por «//», y se pasa a la
// siguiente cuando la palabra no cabe; una palabra más larga que lineWidth
// va sola en su línea, sin partir. Un párrafo vacío da una línea «//». Los
// saltos de línea del texto nunca se escriben tal cual, porque un salto
// dentro de un comentario // lo terminaría y el resto se leería como
// código.
func comment(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	// Go no admite la marca BOM (U+FEFF) en ningún punto del código salvo
	// al principio del fichero, ni siquiera dentro de un comentario; la
	// configuración sí la admite en una cadena, así que se sustituye por
	// U+FFFD, como hacen los escritores con los caracteres que no pueden
	// escribir.
	text = strings.ReplaceAll(text, "\uFEFF", "\uFFFD")

	var lines []string
	for _, para := range strings.Split(text, "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			lines = append(lines, "//")
			continue
		}
		line := "//"
		for _, w := range words {
			if line != "//" && utf8.RuneCountInString(line)+1+utf8.RuneCountInString(w) > lineWidth {
				lines = append(lines, line)
				line = "//"
			}
			line += " " + w
		}
		lines = append(lines, line)
	}

	return strings.Join(lines, "\n")
}

// caseList devuelve las etiquetas como la lista de un case de Go: literales
// entre comillas separados por comas, con un salto de línea tras la coma
// cuando la línea pasaría de lineWidth (go/format sangra las líneas de
// continuación).
func caseList(tags []string) string {
	var b strings.Builder
	width := 0
	for i, tag := range tags {
		lit := strconv.Quote(tag)
		if i > 0 {
			if width+2+len(lit) > lineWidth {
				b.WriteString(",\n")
				width = 0
			} else {
				b.WriteString(", ")
				width += 2
			}
		}
		b.WriteString(lit)
		width += len(lit)
	}

	return b.String()
}
