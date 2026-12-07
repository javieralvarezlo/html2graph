package genconfig

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/javieralvarezlo/html2graph/internal/htmltok"
	"github.com/javieralvarezlo/html2graph/internal/jsontok"
	"github.com/javieralvarezlo/html2graph/internal/model"
	"github.com/javieralvarezlo/html2graph/internal/parser"
	"github.com/javieralvarezlo/html2graph/internal/rules"
	"github.com/javieralvarezlo/html2graph/internal/token"
)

// TestPosiciones comprueba la correspondencia en que se basan las
// posiciones de los errores: el nodo con ID i nace en el i-ésimo token
// apuntado por positionRecorder. Para cada nodo, el texto del documento en
// su posición tiene que empezar por lo que el nodo representa: '{', '[', la
// clave entre comillas o el literal del valor.
func TestPosiciones(t *testing.T) {
	docs := []string{
		`{}`,
		`[]`,
		`42`,
		`"hola"`,
		`{"a": 1, "b": [true, false, null], "c": {}}`,
		"{\n  \"nombre\": \"x\",\n  \"categorias\": {\n    \"vacia\": [],\n    \"t\": [\"td\", \"tr\"]\n  },\n\t\"n\": [[], [[1]], {\"k\": [{}]}]\n}",
		"[\n {\"a\": [], \"b\": {\"c\": [\"á\", -1.5e3]}},\n []\n]",
	}
	for _, doc := range docs {
		rec := &positionRecorder{t: jsontok.New(doc)}
		root, err := parser.ParseJSON(rec)
		if err != nil {
			t.Fatalf("%q: %v", doc, err)
		}

		lines := strings.Split(doc, "\n")
		count := 0
		var walk func(n *model.Node)
		walk = func(n *model.Node) {
			count++
			if n.ID >= len(rec.positions) {
				t.Fatalf("%q: el nodo %d no tiene posición", doc, n.ID)
			}
			p := rec.positions[n.ID]
			rest := string([]rune(lines[p.line-1])[p.col-1:])
			want := n.Label
			switch n.Kind {
			case model.JSONObject:
				want = "{"
			case model.JSONArray:
				want = "["
			case model.JSONKey:
				want = `"` + n.Label + `"`
			}
			if !strings.HasPrefix(rest, want) {
				t.Errorf("%q: el nodo %d (%s) está en %d:%d, donde empieza %q", doc, n.ID, n.Label, p.line, p.col, rest)
			}
			for _, c := range n.Children {
				walk(c)
			}
		}
		walk(root)
		if count != len(rec.positions) {
			t.Errorf("%q: %d nodos y %d posiciones", doc, count, len(rec.positions))
		}
	}
}

// TestParse comprueba configuraciones correctas: los valores por defecto,
// todos los campos y la resolución de las acciones, que no depende del
// orden de los campos.
func TestParse(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want Config
	}{
		{
			name: "mínima, con los valores por defecto",
			src:  `{"nombre": "x", "categorias": {"t": ["td"]}}`,
			want: Config{
				Nombre: "x", Fichero: "dir/x.json",
				Categorias: []Categoria{{"t", []string{"td"}, rules.Include}},
				Otros:      rules.Include, Textos: true, Atributos: rules.AttrsInNode,
			},
		},
		{
			name: "todos los campos",
			src: `{"nombre": "a-1", "descripcion": "d", "categorias": {"t": ["td", "tr"], "f": ["form"], "v": []},
				"acciones": {"f": "ignorar", "t": "incluir"}, "otros": "aplanar", "textos": false, "atributos": "como_hijos"}`,
			want: Config{
				Nombre: "a-1", Descripcion: "d", Fichero: "dir/x.json",
				Categorias: []Categoria{
					{"t", []string{"td", "tr"}, rules.Include},
					{"f", []string{"form"}, rules.Ignore},
					{"v", nil, rules.Flatten},
				},
				Otros: rules.Flatten, Textos: false, Atributos: rules.AttrsAsChildren,
			},
		},
		{
			name: "acciones y otros antes que las categorías",
			src:  `{"acciones": {"b": "aplanar"}, "otros": "ignorar", "atributos": "ninguno", "nombre": "x", "categorias": {"a": ["p"], "b": ["span"]}}`,
			want: Config{
				Nombre: "x", Fichero: "dir/x.json",
				Categorias: []Categoria{{"a", []string{"p"}, rules.Ignore}, {"b", []string{"span"}, rules.Flatten}},
				Otros:      rules.Ignore, Textos: true, Atributos: rules.AttrsNone,
			},
		},
		{
			name: "etiquetas con todos los caracteres admitidos",
			src:  `{"nombre": "x", "categorias": {"c": ["x-y", "a_b", "svg:rect", "a.b", "h1", "ñandú"]}}`,
			want: Config{
				Nombre: "x", Fichero: "dir/x.json",
				Categorias: []Categoria{{"c", []string{"x-y", "a_b", "svg:rect", "a.b", "h1", "ñandú"}, rules.Include}},
				Otros:      rules.Include, Textos: true,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, _, err := Parse(tt.src, "dir/x.json")
			if err != nil {
				t.Fatal(err)
			}
			if !equalConfig(*cfg, tt.want) {
				t.Errorf("obtenido:\n%+v\nesperado:\n%+v", *cfg, tt.want)
			}
		})
	}
}

// equalConfig dice si dos configuraciones son iguales campo a campo.
func equalConfig(a, b Config) bool {
	return a.Nombre == b.Nombre && a.Descripcion == b.Descripcion && a.Fichero == b.Fichero &&
		a.Otros == b.Otros && a.Textos == b.Textos && a.Atributos == b.Atributos &&
		slices.EqualFunc(a.Categorias, b.Categorias, func(x, y Categoria) bool {
			return x.Nombre == y.Nombre && x.Accion == y.Accion && slices.Equal(x.Etiquetas, y.Etiquetas)
		})
}

// TestAvisos comprueba que una categoría sin etiquetas da un aviso con su
// posición, sin impedir la configuración.
func TestAvisos(t *testing.T) {
	src := "{\"nombre\": \"x\",\n \"categorias\": {\"a\": [], \"b\": [\"p\"], \"c\": [ ]}}"
	cfg, avisos, err := Parse(src, "x.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Categorias) != 3 {
		t.Errorf("categorías: %+v", cfg.Categorias)
	}
	var got []string
	for _, a := range avisos {
		got = append(got, a.String())
	}
	want := []string{
		`2:22: la categoría "a" no tiene etiquetas: no afecta a ningún elemento`,
		`2:43: la categoría "c" no tiene etiquetas: no afecta a ningún elemento`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("avisos:\n%q\nesperados:\n%q", got, want)
	}
}

// TestErrores comprueba errores que no tienen un fichero en config/error
// (que prueba cmd/gen): variantes de las sugerencias y de los tipos.
func TestErrores(t *testing.T) {
	tests := []struct {
		name, src, want string
	}{
		{"documento vacío", ``, "1:1: documento vacío: no hay ningún valor JSON"},
		{"raíz cadena", `"x"`, "1:1: la configuración debe ser un objeto JSON ({ … }) y es una cadena"},
		{"raíz null", `null`, "1:1: la configuración debe ser un objeto JSON ({ … }) y es null"},
		{"campo sin parecido", `{"zzz": 1}`, `1:2: campo "zzz" desconocido; los campos admitidos son: nombre, descripcion, categorias, acciones, otros, textos, atributos`},
		{"campo con dos erratas", `{"atributo": 1}`, `1:2: campo "atributo" desconocido: ¿quería decir "atributos"?`},
		{"descripcion no cadena", `{"descripcion": ["a"]}`, `1:17: el campo "descripcion" debe ser una cadena y es un array`},
		{"otros no cadena", `{"otros": true}`, `1:11: el campo "otros" debe ser una cadena y es un booleano`},
		{"atributos no cadena", `{"atributos": {}}`, `1:15: el campo "atributos" debe ser una cadena y es un objeto`},
		{"textos null", `{"textos": null}`, `1:12: el campo "textos" debe ser true o false y es null`},
		{"nombre con espacio", `{"nombre": "a b"}`, `1:12: nombre "a b" no válido: el carácter ' ' (espacio) no se admite; se usa como nombre de directorio y de binario y solo puede contener minúsculas (a-z), cifras y '-'`},
		{"nombre con guion final", `{"nombre": "a-"}`, `1:12: nombre "a-" no válido: no puede empezar ni terminar por '-'`},
		{"categoría que empieza por cifra", `{"categorias": {"1a": []}}`, `1:17: nombre de categoría "1a" no válido: debe empezar por una minúscula (a-z) y seguir con minúsculas, cifras o '_'`},
		{"categoría con guion", `{"categorias": {"a-b": []}}`, `1:17: nombre de categoría "a-b" no válido: debe empezar por una minúscula (a-z) y seguir con minúsculas, cifras o '_'`},
		{"etiqueta que empieza por cifra", `{"categorias": {"a": ["1h"]}}`, `1:23: etiqueta "1h" no válida en la categoría "a": debe empezar por una letra y empieza por '1'`},
		{"etiqueta con mayúscula no ASCII", `{"categorias": {"a": ["Ñu"]}}`, `1:23: etiqueta "Ñu" no válida en la categoría "a": el tokenizer HTML pasa los nombres de etiqueta a minúsculas y nunca coincidiría; escriba "ñu"`},
		{"acción no cadena", `{"nombre": "x", "categorias": {"a": []}, "acciones": {"a": 1}}`, `1:60: la acción de la categoría "a" debe ser una cadena y es un número`},
		{"acción de categoría sin categorías", `{"nombre": "x", "categorias": {}, "acciones": {"a": "incluir"}}`, `1:48: la categoría "a" de "acciones" no está definida en "categorias", que no tiene ninguna`},
		{"acción de categoría sin parecido", `{"nombre": "x", "categorias": {"tablas": [], "listas": []}, "acciones": {"formularios": "incluir"}}`, `1:74: la categoría "formularios" de "acciones" no está definida en "categorias"; las categorías definidas son: tablas, listas`},
		{"acción de categoría definida después", `{"acciones": {"tabla": "incluir"}, "nombre": "x", "categorias": {"tablas": []}}`, `1:15: la categoría "tabla" de "acciones" no está definida en "categorias": ¿quería decir "tablas"?`},
		{"falta nombre con otros campos", "\n  {\"categorias\": {}}", `2:3: falta el campo obligatorio "nombre"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := Parse(tt.src, "x.json")
			if err == nil {
				t.Fatal("no hay error")
			}
			if err.Error() != tt.want {
				t.Errorf("error:\n%s\nesperado:\n%s", err, tt.want)
			}
		})
	}
}

// TestLoad comprueba que Load pone el fichero delante de los errores y que
// un fichero que no existe es un error sin posición.
func TestLoad(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mal.json")
	if err := os.WriteFile(path, []byte(`{"nombre": 1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, err := Load(path)
	if want := path + `:1:12: el campo "nombre" debe ser una cadena y es un número`; err == nil || err.Error() != want {
		t.Errorf("error: %v\nesperado: %s", err, want)
	}

	missing := filepath.Join(dir, "no.json")
	_, _, err = Load(missing)
	if err == nil || !strings.HasPrefix(err.Error(), "no se puede leer «"+missing+"»: ") {
		t.Errorf("error: %v", err)
	}
}

// TestNombresDeEtiqueta comprueba que checkTagName acepta exactamente los
// nombres que el tokenizer HTML lee tal cual en <nombre>: es la misma regla,
// escrita aquí para no exportarla desde htmltok, y esta prueba impide que se
// separen.
func TestNombresDeEtiqueta(t *testing.T) {
	names := []string{
		"p", "h1", "x-y", "a_b", "svg:rect", "a.b", "ñandú", "日本", "a1-_:.",
		"TD", "Td", "É", "1h", "-x", "_x", ":x", ".x", "a b", "a/b", "a\"b", "a>b", "a=b", "a'b", "a!", "a ",
	}
	for _, name := range names {
		valid := checkTagName(name) == ""
		tok, err := htmltok.New("<" + name + ">").Next()
		readsSame := err == nil && tok.Kind == token.StartTag && tok.Value == name
		if valid != readsSame {
			t.Errorf("%q: válida según checkTagName = %v; el tokenizer HTML la lee tal cual = %v (%v %v)",
				name, valid, readsSame, tok, err)
		}
	}
	if checkTagName("") == "" {
		t.Error("la etiqueta vacía no debe ser válida")
	}
}

// todosCategorias son las categorías de config/todos.json, en el orden del
// enunciado.
var todosCategorias = []string{
	"raiz", "metadatos", "contenido_raiz", "seccion", "bloque_texto", "texto_en_linea", "multimedia",
	"incrustado", "scripts", "edicion", "tablas", "formularios", "interactivos", "otros_elementos",
}

// proyecto son las configuraciones de config/ que forman parte del
// proyecto. Las que se añadan (por ejemplo, para probar el generador) solo
// tienen que ser correctas: pueden tener avisos y categorías propias.
var proyecto = []string{"atributos", "tablas", "texto", "todos"}

// TestConfiguracionesDelProyecto comprueba las configuraciones de config/:
// todas son correctas; las del proyecto, además, no tienen avisos, se
// llaman como su fichero, y cada una de sus categorías tiene las mismas
// etiquetas que en todos.json, que tiene las catorce categorías en el
// orden del enunciado con todo incluido.
func TestConfiguracionesDelProyecto(t *testing.T) {
	paths, err := filepath.Glob("../../config/*.json")
	if err != nil || len(paths) == 0 {
		t.Fatalf("no hay configuraciones: %v", err)
	}
	for _, name := range proyecto {
		if !slices.Contains(paths, filepath.Join("..", "..", "config", name+".json")) {
			t.Errorf("falta la configuración del proyecto config/%s.json", name)
		}
	}
	todos, _, err := Load("../../config/todos.json")
	if err != nil {
		t.Fatal(err)
	}

	var names []string
	for _, c := range todos.Categorias {
		names = append(names, c.Nombre)
		if c.Accion != rules.Include {
			t.Errorf("todos.json: la categoría %s no se incluye", c.Nombre)
		}
	}
	if !slices.Equal(names, todosCategorias) {
		t.Errorf("categorías de todos.json:\n%v\nesperadas:\n%v", names, todosCategorias)
	}
	if todos.Otros != rules.Include || !todos.Textos || todos.Atributos != rules.AttrsInNode {
		t.Errorf("todos.json debe equivaler a rules.Default: %+v", todos)
	}
	tags := map[string][]string{}
	for _, c := range todos.Categorias {
		tags[c.Nombre] = c.Etiquetas
	}

	for _, path := range paths {
		cfg, avisos, err := Load(path)
		if err != nil {
			t.Errorf("%v", err)
			continue
		}
		if !slices.Contains(proyecto, strings.TrimSuffix(filepath.Base(path), ".json")) {
			continue
		}
		if len(avisos) > 0 {
			t.Errorf("%s: avisos %v", path, avisos)
		}
		if base := strings.TrimSuffix(filepath.Base(path), ".json"); cfg.Nombre != base {
			t.Errorf("%s: el nombre %q no coincide con el del fichero", path, cfg.Nombre)
		}
		for _, c := range cfg.Categorias {
			want, ok := tags[c.Nombre]
			if !ok {
				t.Errorf("%s: la categoría %s no está en todos.json", path, c.Nombre)
			} else if !slices.Equal(c.Etiquetas, want) {
				t.Errorf("%s: la categoría %s tiene las etiquetas %v y en todos.json %v", path, c.Nombre, c.Etiquetas, want)
			}
		}
	}
}

// TestNombresDeAccionesYModos comprueba los nombres de la configuración de
// cada acción y cada modo.
func TestNombresDeAccionesYModos(t *testing.T) {
	if got := []string{ActionName(rules.Include), ActionName(rules.Ignore), ActionName(rules.Flatten), ActionName(rules.Action(9))}; !slices.Equal(got, []string{"incluir", "ignorar", "aplanar", "Action(9)"}) {
		t.Errorf("acciones: %v", got)
	}
	if got := []string{AttrModeName(rules.AttrsInNode), AttrModeName(rules.AttrsAsChildren), AttrModeName(rules.AttrsNone), AttrModeName(rules.AttrMode(9))}; !slices.Equal(got, []string{"en_nodo", "como_hijos", "ninguno", "AttrMode(9)"}) {
		t.Errorf("modos: %v", got)
	}
}

// TestSuggest comprueba que solo se sugiere un nombre parecido cuando la
// diferencia es una errata y no la mitad del nombre.
func TestSuggest(t *testing.T) {
	names := []string{"atributos", "metadatos", "a"}
	tests := []struct {
		s    string
		want string
		ok   bool
	}{
		{"atirbutos", "atributos", true},
		{"metadato", "metadatos", true},
		{"b", "", false},
		{"xyz", "", false},
	}
	for _, tt := range tests {
		if got, ok := suggest(tt.s, names); got != tt.want || ok != tt.ok {
			t.Errorf("suggest(%q) = %q, %v; se esperaba %q, %v", tt.s, got, ok, tt.want, tt.ok)
		}
	}
}

// TestWindowsReserved comprueba los nombres de dispositivo de Windows.
func TestWindowsReserved(t *testing.T) {
	for _, s := range []string{"con", "prn", "aux", "nul", "com1", "com9", "lpt1", "lpt9"} {
		if !windowsReserved(s) {
			t.Errorf("%q debería estar reservado", s)
		}
	}
	for _, s := range []string{"cons", "com", "com0", "lpt10", "tablas", "null"} {
		if windowsReserved(s) {
			t.Errorf("%q no debería estar reservado", s)
		}
	}
}
