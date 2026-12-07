// Package genconfig lee y comprueba la configuración del generador de
// transformadores (cmd/gen): un documento JSON que dice qué etiquetas HTML
// forman cada categoría, qué se hace con cada categoría y con las etiquetas
// que no están en ninguna, si los textos generan nodo y dónde van los
// atributos.
//
// En el generador (el patrón tier generator de Herrington) la configuración
// es la definición abstracta de la que sale el código; este paquete la
// convierte en un Config ya validado, que es lo único que reciben las
// plantillas de internal/gen. La sintaxis JSON la comprueban el tokenizer y
// el parser propios del proyecto (jsontok y parser.ParseJSON), y el
// significado lo comprueba este paquete sobre el árbol que devuelven. Todos
// los errores llevan la línea y la columna del elemento culpable.
//
// Formato:
//
//	{
//	  "nombre": "tablas",                         obligatorio
//	  "descripcion": "Solo las tablas",           opcional, ""
//	  "categorias": {"tablas": ["table", "tr"]},  obligatorio
//	  "acciones": {"tablas": "incluir"},          opcional, {}
//	  "otros": "aplanar",                         opcional, "incluir"
//	  "textos": true,                             opcional, true
//	  "atributos": "en_nodo"                      opcional, "en_nodo"
//	}
//
// Los valores por defecto son los de rules.Default. Una categoría sin acción
// toma la de "otros".
package genconfig

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/javieralvarezlo/html2graph/internal/jsontok"
	"github.com/javieralvarezlo/html2graph/internal/model"
	"github.com/javieralvarezlo/html2graph/internal/parser"
	"github.com/javieralvarezlo/html2graph/internal/rules"
	"github.com/javieralvarezlo/html2graph/internal/token"
)

// Config es una configuración del generador ya comprobada.
type Config struct {
	Nombre      string // nombre del transformador: [a-z0-9-], sin '-' en los bordes
	Descripcion string // descripción libre; puede estar vacía
	Fichero     string // ruta del fichero, con '/' (config/tablas.json)

	// Categorías en el orden del fichero, cada una con sus etiquetas en el
	// orden del fichero y su acción ya resuelta.
	Categorias []Categoria

	Otros     rules.Action   // acción de las etiquetas que no están en ninguna categoría
	Textos    bool           // si los textos generan nodo
	Atributos rules.AttrMode // dónde van los atributos
}

// Categoria es un grupo de etiquetas HTML con la misma acción.
type Categoria struct {
	Nombre    string
	Etiquetas []string
	Accion    rules.Action
}

// Aviso es un problema de la configuración que no impide generar el
// transformador, con su posición.
type Aviso struct {
	Line, Col int
	Msg       string
}

// String devuelve el aviso con el formato de los errores, "línea:columna:
// mensaje".
func (a Aviso) String() string {
	return fmt.Sprintf("%d:%d: %s", a.Line, a.Col, a.Msg)
}

// fieldNames son los campos admitidos, en el orden en que se documentan.
var fieldNames = []string{"nombre", "descripcion", "categorias", "acciones", "otros", "textos", "atributos"}

// actionNames y attrModeNames dan el nombre de cada acción y de cada modo en
// la configuración, en el orden en que se enumeran en los mensajes.
var (
	actionNames = []struct {
		name   string
		action rules.Action
	}{
		{"incluir", rules.Include},
		{"ignorar", rules.Ignore},
		{"aplanar", rules.Flatten},
	}
	attrModeNames = []struct {
		name string
		mode rules.AttrMode
	}{
		{"en_nodo", rules.AttrsInNode},
		{"como_hijos", rules.AttrsAsChildren},
		{"ninguno", rules.AttrsNone},
	}
)

// Load lee y comprueba el fichero de configuración path. Los errores con
// posición llevan delante el fichero, como los de munger
// (config/x.json:3:5: mensaje); los avisos se devuelven sin él.
func Load(path string) (*Config, []Aviso, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		var pathErr *fs.PathError
		if errors.As(err, &pathErr) {
			err = pathErr.Err
		}
		return nil, nil, fmt.Errorf("no se puede leer «%s»: %v", path, err)
	}

	cfg, avisos, err := Parse(string(src), path)
	if err != nil {
		return nil, nil, fmt.Errorf("%s:%w", path, err)
	}

	return cfg, avisos, nil
}

// Parse comprueba la configuración src, leída del fichero fichero (cuya
// ruta se guarda, con '/' en todos los sistemas, en Config.Fichero). Los errores son
// *token.PosError: los del tokenizer y el parser JSON, tal cual, y los del
// significado de la configuración. Devuelve el primer error que encuentra.
func Parse(src, fichero string) (*Config, []Aviso, error) {
	// El tokenizer va envuelto en uno que apunta la posición de cada nodo
	// que crea el parser (véase positionRecorder).
	rec := &positionRecorder{t: jsontok.New(src)}
	root, err := parser.ParseJSON(rec)
	if err != nil {
		return nil, nil, err
	}

	c := &checker{
		positions: rec.positions,
		cfg: &Config{
			Fichero: filepath.ToSlash(fichero),
			Otros:   rules.Include,
			Textos:  true,
		},
		tags: map[string]tagSite{},
	}
	if err := c.check(root); err != nil {
		return nil, nil, err
	}

	return c.cfg, c.avisos, nil
}

// checker guarda el estado de la comprobación de una configuración.
type checker struct {
	positions []position // posición de cada nodo, por ID
	cfg       *Config
	avisos    []Aviso

	// Etiquetas ya vistas, para detectar las repetidas.
	tags map[string]tagSite
}

// tagSite es dónde apareció una etiqueta: su categoría y su posición.
type tagSite struct {
	category string
	pos      position
}

// errorf devuelve un error en la posición del nodo n.
func (c *checker) errorf(n *model.Node, format string, args ...any) error {
	p := c.positions[n.ID]
	return token.Errorf(p.line, p.col, format, args...)
}

// warnf añade un aviso en la posición del nodo n.
func (c *checker) warnf(n *model.Node, format string, args ...any) {
	p := c.positions[n.ID]
	c.avisos = append(c.avisos, Aviso{Line: p.line, Col: p.col, Msg: fmt.Sprintf(format, args...)})
}

// check comprueba el árbol de la configuración y rellena c.cfg. Los campos
// se comprueban en el orden del fichero; después, que estén los
// obligatorios; y por último que las acciones nombren categorías definidas,
// porque las categorías pueden ir detrás de las acciones.
func (c *checker) check(root *model.Node) error {
	if root.Kind != model.JSONObject {
		return c.errorf(root, "la configuración debe ser un objeto JSON ({ … }) y es %s", describe(root))
	}

	seen := map[string]bool{}
	var actions *model.Node
	for _, key := range root.Children {
		value := key.Children[0]
		var err error
		switch key.Label {
		case "nombre":
			err = c.name(key, value)
		case "descripcion":
			c.cfg.Descripcion, err = c.stringField(key, value)
		case "categorias":
			err = c.categories(key, value)
		case "acciones":
			// Se resuelven al final; ahora solo se comprueba el tipo.
			err = c.requireKind(key, value, model.JSONObject, "un objeto")
			actions = value
		case "otros":
			err = c.otherAction(key, value)
		case "textos":
			err = c.texts(key, value)
		case "atributos":
			err = c.attrMode(key, value)
		default:
			err = c.unknownField(key)
		}
		if err != nil {
			return err
		}
		seen[key.Label] = true
	}

	// Los campos que faltan se señalan en la llave del objeto raíz, que es
	// donde habría que añadirlos.
	for _, f := range []string{"nombre", "categorias"} {
		if !seen[f] {
			return c.errorf(root, "falta el campo obligatorio %q", f)
		}
	}

	return c.actions(actions)
}

// unknownField devuelve el error de un campo que no existe, con una
// sugerencia si se parece a uno que sí existe (una errata).
func (c *checker) unknownField(key *model.Node) error {
	if s, ok := suggest(key.Label, fieldNames); ok {
		return c.errorf(key, "campo %q desconocido: ¿quería decir %q?", key.Label, s)
	}

	return c.errorf(key, "campo %q desconocido; los campos admitidos son: %s", key.Label, strings.Join(fieldNames, ", "))
}

// requireKind exige que el valor del campo key sea de la clase kind, que en
// los mensajes se llama want.
func (c *checker) requireKind(key, value *model.Node, kind model.NodeKind, want string) error {
	if value.Kind != kind {
		return c.errorf(value, "el campo %q debe ser %s y es %s", key.Label, want, describe(value))
	}

	return nil
}

// stringField devuelve el contenido del campo key, que tiene que ser una
// cadena.
func (c *checker) stringField(key, value *model.Node) (string, error) {
	s, ok := stringValue(value)
	if !ok {
		return "", c.errorf(value, "el campo %q debe ser una cadena y es %s", key.Label, describe(value))
	}

	return s, nil
}

// name comprueba el nombre del transformador: da nombre al directorio
// transformadores/<nombre> y al binario munger-<nombre>, así que solo puede
// tener minúsculas ASCII, cifras y guiones, y no empezar ni terminar por un
// guion (se confundiría con una opción o quedaría «munger--x»).
func (c *checker) name(key, value *model.Node) error {
	s, err := c.stringField(key, value)
	if err != nil {
		return err
	}
	if s == "" {
		return c.errorf(value, "el campo \"nombre\" no puede estar vacío: da nombre al directorio transformadores/<nombre> y al binario munger-<nombre>")
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return c.errorf(value, "nombre %q no válido: el carácter %s no se admite; "+
				"se usa como nombre de directorio y de binario y solo puede contener minúsculas (a-z), cifras y '-'",
				s, token.Describe(r))
		}
	}
	if strings.HasPrefix(s, "-") || strings.HasSuffix(s, "-") {
		return c.errorf(value, "nombre %q no válido: no puede empezar ni terminar por '-'", s)
	}
	// Windows no permite estos nombres de fichero ni de directorio, con o
	// sin extensión.
	if windowsReserved(s) {
		return c.errorf(value, "nombre %q no válido: es un nombre reservado en Windows y no podría crearse el directorio transformadores/%s", s, s)
	}
	// La orden go se salta los directorios testdata y vendor en los
	// patrones como ./...: el transformador compilaría, pero make test,
	// go vet y make dist no lo verían nunca.
	if s == "testdata" || s == "vendor" {
		return c.errorf(value, "nombre %q no válido: la orden go no incluye un directorio transformadores/%s en ./..., y el transformador quedaría fuera de las pruebas y de make dist", s, s)
	}
	c.cfg.Nombre = s

	return nil
}

// categories comprueba el objeto de categorías: cada clave es el nombre de
// una categoría y su valor, la lista de sus etiquetas.
func (c *checker) categories(key, value *model.Node) error {
	if err := c.requireKind(key, value, model.JSONObject, "un objeto"); err != nil {
		return err
	}

	for _, catKey := range value.Children {
		name := catKey.Label
		if !isCategoryName(name) {
			return c.errorf(catKey, "nombre de categoría %q no válido: debe empezar por una minúscula (a-z) y seguir con minúsculas, cifras o '_'", name)
		}
		list := catKey.Children[0]
		if list.Kind != model.JSONArray {
			return c.errorf(list, "la categoría %q debe ser un array de etiquetas y es %s", name, describe(list))
		}
		if len(list.Children) == 0 {
			c.warnf(list, "la categoría %q no tiene etiquetas: no afecta a ningún elemento", name)
		}

		cat := Categoria{Nombre: name}
		for _, item := range list.Children {
			tag, err := c.tag(name, item)
			if err != nil {
				return err
			}
			cat.Etiquetas = append(cat.Etiquetas, tag)
		}
		c.cfg.Categorias = append(c.cfg.Categorias, cat)
	}

	return nil
}

// tag comprueba una etiqueta de la categoría category y la devuelve. Tiene
// que ser una cadena, un nombre de etiqueta que el tokenizer HTML pueda
// producir y no estar ya en ninguna categoría.
func (c *checker) tag(category string, item *model.Node) (string, error) {
	tag, ok := stringValue(item)
	if !ok {
		return "", c.errorf(item, "las etiquetas de la categoría %q deben ser cadenas y esta es %s", category, describe(item))
	}
	if msg := checkTagName(tag); msg != "" {
		return "", c.errorf(item, "etiqueta %q no válida en la categoría %q: %s", tag, category, msg)
	}

	// Una etiqueta repetida haría ambigua la acción: se señala la segunda
	// aparición y se cita la primera.
	p := c.positions[item.ID]
	first, repeated := c.tags[tag]
	switch {
	case repeated && first.category == category:
		return "", c.errorf(item, "etiqueta %q repetida en la categoría %q (ya aparece en %d:%d)",
			tag, category, first.pos.line, first.pos.col)
	case repeated:
		return "", c.errorf(item, "etiqueta %q repetida: ya está en la categoría %q (%d:%d) y no puede estar también en %q",
			tag, first.category, first.pos.line, first.pos.col, category)
	}
	c.tags[tag] = tagSite{category: category, pos: p}

	return tag, nil
}

// checkTagName devuelve por qué tag no es un nombre de etiqueta válido, o ""
// si lo es. La regla es la del tokenizer HTML (internal/htmltok): empieza
// por una letra y sigue con letras, dígitos, '-', '_', ':' o '.'. Además
// tiene que estar en minúsculas: el tokenizer pasa los nombres a minúsculas,
// así que una etiqueta con mayúsculas nunca coincidiría con ningún elemento.
func checkTagName(tag string) string {
	if tag == "" {
		return "la etiqueta está vacía"
	}
	for i, r := range []rune(tag) {
		switch {
		case i == 0 && !unicode.IsLetter(r):
			return fmt.Sprintf("debe empezar por una letra y empieza por %s", token.Describe(r))
		case !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("-_:.", r):
			return fmt.Sprintf("el carácter %s no se admite; un nombre de etiqueta solo contiene letras, cifras, '-', '_', ':' y '.'",
				token.Describe(r))
		}
	}
	if lower := strings.Map(unicode.ToLower, tag); lower != tag {
		return fmt.Sprintf("el tokenizer HTML pasa los nombres de etiqueta a minúsculas y nunca coincidiría; escriba %q", lower)
	}

	return ""
}

// isCategoryName dice si s es un nombre de categoría válido: una minúscula
// ASCII seguida de minúsculas, cifras o '_'. Es la forma de los nombres del
// enunciado (contenido_raiz) y vale como comentario en el código generado.
func isCategoryName(s string) bool {
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_') {
			return false
		}
	}

	return true
}

// actions comprueba el objeto de acciones (categoría → acción), nil si la
// configuración no lo tiene, y fija la acción de cada categoría. Las
// categorías que no aparecen toman la acción de "otros"; como las
// categorías y "otros" pueden ir detrás de las acciones, se resuelve aquí,
// al final.
func (c *checker) actions(obj *model.Node) error {
	explicit := map[string]rules.Action{}
	var keys []*model.Node
	if obj != nil {
		keys = obj.Children
	}
	for _, key := range keys {
		if c.category(key.Label) == nil {
			return c.unknownCategory(key)
		}
		s, ok := stringValue(key.Children[0])
		if !ok {
			return c.errorf(key.Children[0], "la acción de la categoría %q debe ser una cadena y es %s", key.Label, describe(key.Children[0]))
		}
		a, ok := parseAction(s)
		if !ok {
			return c.errorf(key.Children[0], "acción %q no válida para la categoría %q; las acciones válidas son: %s",
				s, key.Label, actionList())
		}
		explicit[key.Label] = a
	}

	for i := range c.cfg.Categorias {
		cat := &c.cfg.Categorias[i]
		a, ok := explicit[cat.Nombre]
		if !ok {
			a = c.cfg.Otros
		}
		cat.Accion = a
	}

	return nil
}

// unknownCategory devuelve el error de una acción para una categoría que no
// está definida, con una sugerencia si se parece a una que sí lo está.
func (c *checker) unknownCategory(key *model.Node) error {
	var names []string
	for _, cat := range c.cfg.Categorias {
		names = append(names, cat.Nombre)
	}
	if s, ok := suggest(key.Label, names); ok {
		return c.errorf(key, "la categoría %q de \"acciones\" no está definida en \"categorias\": ¿quería decir %q?", key.Label, s)
	}
	if len(names) == 0 {
		return c.errorf(key, "la categoría %q de \"acciones\" no está definida en \"categorias\", que no tiene ninguna", key.Label)
	}

	return c.errorf(key, "la categoría %q de \"acciones\" no está definida en \"categorias\"; las categorías definidas son: %s",
		key.Label, strings.Join(names, ", "))
}

// category devuelve la categoría de nombre name, o nil si no existe.
func (c *checker) category(name string) *Categoria {
	for i := range c.cfg.Categorias {
		if c.cfg.Categorias[i].Nombre == name {
			return &c.cfg.Categorias[i]
		}
	}

	return nil
}

// otherAction comprueba el campo "otros", la acción de las etiquetas que no
// están en ninguna categoría (y de las categorías sin acción propia, que se
// resuelven después, en actions).
func (c *checker) otherAction(key, value *model.Node) error {
	s, err := c.stringField(key, value)
	if err != nil {
		return err
	}
	a, ok := parseAction(s)
	if !ok {
		return c.errorf(value, "acción %q no válida en el campo \"otros\"; las acciones válidas son: %s", s, actionList())
	}
	c.cfg.Otros = a

	return nil
}

// texts comprueba el campo "textos", que tiene que ser true o false.
func (c *checker) texts(key, value *model.Node) error {
	if value.Kind != model.JSONValue || (value.Label != "true" && value.Label != "false") {
		return c.errorf(value, "el campo %q debe ser true o false y es %s", key.Label, describe(value))
	}
	c.cfg.Textos = value.Label == "true"

	return nil
}

// attrMode comprueba el campo "atributos", el modo de los atributos.
func (c *checker) attrMode(key, value *model.Node) error {
	s, err := c.stringField(key, value)
	if err != nil {
		return err
	}
	for _, m := range attrModeNames {
		if m.name == s {
			c.cfg.Atributos = m.mode
			return nil
		}
	}

	names := make([]string, len(attrModeNames))
	for i, m := range attrModeNames {
		names[i] = m.name
	}

	return c.errorf(value, "modo de atributos %q no válido; los modos válidos son: %s", s, strings.Join(names, ", "))
}

// parseAction devuelve la acción de nombre s.
func parseAction(s string) (rules.Action, bool) {
	for _, a := range actionNames {
		if a.name == s {
			return a.action, true
		}
	}

	return 0, false
}

// actionList devuelve los nombres de las acciones separados por comas.
func actionList() string {
	names := make([]string, len(actionNames))
	for i, a := range actionNames {
		names[i] = a.name
	}

	return strings.Join(names, ", ")
}

// ActionName devuelve el nombre de la acción a en la configuración
// (incluir, ignorar, aplanar).
func ActionName(a rules.Action) string {
	for _, n := range actionNames {
		if n.action == a {
			return n.name
		}
	}

	return a.String()
}

// AttrModeName devuelve el nombre del modo m en la configuración (en_nodo,
// como_hijos, ninguno).
func AttrModeName(m rules.AttrMode) string {
	for _, n := range attrModeNames {
		if n.mode == m {
			return n.name
		}
	}

	return m.String()
}

// stringValue devuelve el contenido de n si es una cadena JSON. El parser
// guarda las cadenas con sus comillas en la etiqueta («"Ana"»), así que el
// contenido es la etiqueta sin el primer y el último carácter.
func stringValue(n *model.Node) (string, bool) {
	if n.Kind != model.JSONValue || !strings.HasPrefix(n.Label, `"`) {
		return "", false
	}

	return n.Label[1 : len(n.Label)-1], true
}

// describe nombra la clase de valor de n en los mensajes («un array»).
func describe(n *model.Node) string {
	switch {
	case n.Kind == model.JSONObject:
		return "un objeto"
	case n.Kind == model.JSONArray:
		return "un array"
	case strings.HasPrefix(n.Label, `"`):
		return "una cadena"
	case n.Label == "true" || n.Label == "false":
		return "un booleano"
	case n.Label == "null":
		return "null"
	}

	return "un número"
}

// suggest devuelve el candidato más parecido a s si está a una distancia de
// edición de 2 o menos (una errata: una letra de más, de menos, cambiada o
// dos traspuestas) y esa distancia no pasa de la mitad de la longitud de s:
// en un nombre de una o dos letras, cualquier otro está a una o dos
// ediciones y la sugerencia no tendría sentido.
func suggest(s string, candidates []string) (string, bool) {
	best, bestDist := "", 3
	for _, cand := range candidates {
		if d := editDistance(s, cand); d < bestDist {
			best, bestDist = cand, d
		}
	}
	if best == "" || 2*bestDist > utf8.RuneCountInString(s) {
		return "", false
	}

	return best, true
}

// windowsReserved dice si s es uno de los nombres de dispositivo que Windows
// reserva: con, prn, aux, nul, com1 a com9 y lpt1 a lpt9.
func windowsReserved(s string) bool {
	switch s {
	case "con", "prn", "aux", "nul":
		return true
	}
	if len(s) == 4 && (strings.HasPrefix(s, "com") || strings.HasPrefix(s, "lpt")) {
		return s[3] >= '1' && s[3] <= '9'
	}

	return false
}

// editDistance devuelve la distancia de Levenshtein entre a y b, en
// caracteres: el menor número de inserciones, borrados y sustituciones que
// convierten una en otra. Se calcula por filas, guardando solo la anterior.
func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}

	return prev[len(rb)]
}
