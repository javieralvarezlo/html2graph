# Configuraciones del generador

Este directorio contiene las configuraciones con las que el generador `gen` escribe los transformadores. Cada una es un fichero JSON que dice qué hacer con cada categoría de elementos HTML; `gen` la lee, la valida y escribe el código Go de un transformador, `munger-<nombre>`, con esas reglas incrustadas. El transformador generado no lee la configuración al ejecutarse: las reglas quedan escritas en su código.

| Fichero | Transformador | Qué hace |
|---|---|---|
| `todos.json` | `munger` (el principal) | Todas las categorías incluidas: el árbol completo, con textos y atributos |
| `tablas.json` | `munger-tablas` | Solo la estructura de las tablas; el resto se aplana |
| `texto.json` | `munger-texto` | La estructura del texto (secciones y bloques), sin atributos |
| `atributos.json` | `munger-atributos` | Enlaces, recursos y texto con formato, con cada atributo como un nodo hijo; sin textos |
| `error/` | — | Una configuración errónea por caso, con el mensaje exacto de `gen` en un `.txt` del mismo nombre |

Para generar y compilar un transformador: `make transformador CONFIG=config/<nombre>.json` (o `go run ./cmd/gen -config config/<nombre>.json -build`), que deja el código en `transformadores/<nombre>/` y el programa en `bin/munger-<nombre>`. `make transformadores` hace lo mismo con todas, salvo `todos.json`, cuyas reglas son las de `cmd/munger` (`make generate`).

## Formato

Una configuración es un objeto JSON estricto (RFC 8259: sin comentarios ni comas finales) con estos campos. Solo `nombre` y `categorias` son obligatorios; los demás tienen el valor que reproduce el comportamiento de `munger`.

| Campo | Tipo | Significado | Por defecto |
|---|---|---|---|
| `nombre` | cadena | Nombre del transformador: minúsculas `a-z`, cifras y `-`, sin `-` al principio ni al final, y que no sea un nombre reservado de Windows (`con`, `nul`…) ni `testdata` o `vendor`, que la orden `go` se salta. Da nombre al directorio `transformadores/<nombre>/` y al programa `munger-<nombre>` | Obligatorio |
| `descripcion` | cadena | Texto libre; se copia en el comentario del código generado | `""` |
| `categorias` | objeto | Cada clave es el nombre de una categoría (`[a-z][a-z0-9_]*`) y su valor, la lista de etiquetas HTML que la forman, en minúsculas. Una etiqueta solo puede estar en una categoría | Obligatorio |
| `acciones` | objeto | Categoría → acción: `incluir`, `ignorar` o `aplanar`. Una categoría sin acción toma la de `otros` | `{}` |
| `otros` | cadena | Acción de las etiquetas que no están en ninguna categoría | `"incluir"` |
| `textos` | booleano | Si los textos generan nodo | `true` |
| `atributos` | cadena | `en_nodo` (dentro de la etiqueta del nodo: `a href="…"`), `como_hijos` (un nodo hijo `href="…"` por atributo) o `ninguno` | `"en_nodo"` |

Las tres acciones:

| Acción | Qué le pasa al elemento | Y a su contenido |
|---|---|---|
| `incluir` | Genera un nodo | Sus hijos cuelgan de él |
| `ignorar` | Desaparece | Desaparece con él (textos incluidos) |
| `aplanar` | Desaparece | Sus hijos pasan a colgar de su padre, en el mismo orden; un elemento aplanado sin hijos desaparece sin dejar nada |

Las reglas solo se aplican a los elementos HTML: un documento JSON da el mismo grafo con cualquier transformador. Si al aplanar la raíz (`html` con `aplanar`) quedaran varios nodos sin padre, el transformador termina con un error (código 1), porque un grafo de árbol tiene una sola raíz.

### Convenciones de este directorio

Una configuración puede definir las categorías que quiera, con los nombres y las etiquetas que quiera. Las cuatro del repositorio (`todos`, `tablas`, `texto` y `atributos`) cumplen además dos convenciones, que comprueba `make test`, para que una misma categoría signifique lo mismo en todos sus transformadores:

- El fichero se llama como su campo `nombre`: `tablas.json` tiene `"nombre": "tablas"`.
- Cada categoría que usa es una de las catorce de `todos.json`, con exactamente las mismas etiquetas.

De cualquier otra configuración de `config/`, `make test` solo comprueba que es correcta. Conviene, de todos modos, que el fichero se llame como su `nombre`: `make generate` genera cada `config/<x>.json` en `transformadores/<nombre>/`, y `make dist` nombra los binarios por ese directorio.

### Las catorce categorías

Son las del enunciado, con estos cambios: `kbd` en lugar de la errata `kdb`; añadidas `base`, `hgroup`, `search`, `menu`, `br`, `strong`, `sub`, `audio`, `svg` y `math`, elementos de HTML5 que faltaban (por ejemplo, `audio` junto a `video`, o `strong` y `sub` junto a `b` y `sup`); y la categoría «otros elementos» se llama `otros_elementos` para no confundirla con el campo `otros`. En `otros_elementos`, `abstract` y `arg` no son elementos HTML y `acronym` y `applet` están obsoletos, pero se mantienen porque el enunciado los pone como ejemplo.

| Categoría | Etiquetas |
|---|---|
| `raiz` | html |
| `metadatos` | link, meta, style, title, base |
| `contenido_raiz` | head, body |
| `seccion` | address, article, aside, footer, header, h1, h2, h3, h4, h5, h6, main, nav, section, hgroup, search |
| `bloque_texto` | blockquote, dd, div, dl, dt, figcaption, figure, hr, li, ol, p, pre, ul, menu |
| `texto_en_linea` | a, abbr, b, bdi, bdo, cite, code, data, dfn, em, i, kbd, mark, q, rb, rp, rt, rtc, ruby, s, samp, small, span, sup, time, u, var, wbr, br, strong, sub |
| `multimedia` | area, img, map, track, video, audio |
| `incrustado` | embed, object, param, iframe, picture, source, svg, math |
| `scripts` | canvas, noscript, script |
| `edicion` | del, ins |
| `tablas` | caption, col, colgroup, table, tbody, td, tfoot, th, thead, tr |
| `formularios` | button, datalist, fieldset, form, input, label, legend, meter, optgroup, option, output, progress, select, textarea |
| `interactivos` | details, dialog, summary |
| `otros_elementos` | slot, template, abstract, acronym, arg, applet |

## Las configuraciones y su resultado

Las imágenes son las salidas DOT dibujadas con Graphviz (`make imagenes`, en `ejemplos/imagenes/`). Las salidas completas, en los siete formatos, están en `ejemplos/ok/salidas/<entrada>/` para `munger` y en `ejemplos/transformadores/<nombre>/<entrada>/` para los generados.

### `todos.json` → `munger`

Las catorce categorías con la acción `incluir`, `otros` también `incluir`, textos y atributos en el nodo. Es el transformador principal: sus reglas generadas (`cmd/munger/rules_gen.go`) devuelven lo mismo que las reglas por defecto para cualquier etiqueta, y una prueba lo comprueba etiqueta por etiqueta. Con el HTML del enunciado da 18 nodos; con `rico.html`, 37.

![munger con el HTML del enunciado](../ejemplos/imagenes/munger-enunciado.png)

### `tablas.json` → `munger-tablas`

```json
{
  "nombre": "tablas",
  "descripcion": "Solo la estructura de las tablas; el resto se aplana",
  "categorias": {
    "raiz": ["html"],
    "metadatos": ["link", "meta", "style", "title", "base"],
    "contenido_raiz": ["head", "body"],
    "tablas": ["caption", "col", "colgroup", "table", "tbody", "td", "tfoot", "th", "thead", "tr"]
  },
  "acciones": {
    "raiz": "incluir",
    "contenido_raiz": "incluir",
    "tablas": "incluir",
    "metadatos": "ignorar"
  },
  "otros": "aplanar",
  "textos": true,
  "atributos": "en_nodo"
}
```

Conserva la raíz, `head`, `body` y la estructura de las tablas con sus atributos; ignora los metadatos (`title` desaparece con su texto, así que `head` queda como hoja) y aplana todo lo demás (`otros: aplanar`), de modo que los textos de párrafos, listas o formularios pasan a colgar directamente de `body`. Con el HTML del enunciado, que no tiene tablas, da 10 nodos; con `rico.html`, 21.

![munger-tablas con rico.html](../ejemplos/imagenes/tablas-rico.png)

El código generado (`transformadores/tablas/rules_gen.go`) es un `switch` sobre el nombre de la etiqueta, con un `case` por categoría (salvo las que no tienen etiquetas), en orden alfabético de categoría y de etiqueta, y la acción de `otros` al final:

```go
func (Rules) ElementAction(tag string) rules.Action {
	switch tag {
	// contenido_raiz
	case "body", "head":
		return rules.Include
	// metadatos
	case "base", "link", "meta", "style", "title":
		return rules.Ignore
	// raiz
	case "html":
		return rules.Include
	// tablas
	case "caption", "col", "colgroup", "table", "tbody", "td", "tfoot", "th",
		"thead", "tr":
		return rules.Include
	}

	return rules.Flatten
}
```

Las etiquetas de una categoría se comparan con `switch` de literales y no con un mapa, para que la política se lea en el propio código y el compilador compruebe que no hay etiquetas repetidas (un `case` repetido no compila). Una categoría sin acción propia aparece con la acción de `otros`. El orden alfabético hace que la misma configuración dé siempre los mismos bytes, aunque se escriba en otro orden. El fichero empieza por `// Code generated by html2graph/cmd/gen from config/tablas.json; DO NOT EDIT.`, con la ruta de la configuración desde la raíz del proyecto, y no se edita: se regenera.

### `texto.json` → `munger-texto`

```json
{
  "nombre": "texto",
  "descripcion": "Estructura de texto, sin atributos: secciones y bloques; el texto en línea se aplana y se descartan metadatos, scripts y contenido multimedia o incrustado",
  "categorias": {
    "raiz": ["html"],
    "metadatos": ["link", "meta", "style", "title", "base"],
    "contenido_raiz": ["head", "body"],
    "seccion": ["address", "article", "aside", "footer", "header", "h1", "h2", "h3", "h4", "h5", "h6", "main", "nav", "section", "hgroup", "search"],
    "bloque_texto": ["blockquote", "dd", "div", "dl", "dt", "figcaption", "figure", "hr", "li", "ol", "p", "pre", "ul", "menu"],
    "texto_en_linea": ["a", "abbr", "b", "bdi", "bdo", "cite", "code", "data", "dfn", "em", "i", "kbd", "mark", "q", "rb", "rp", "rt", "rtc", "ruby", "s", "samp", "small", "span", "sup", "time", "u", "var", "wbr", "br", "strong", "sub"],
    "multimedia": ["area", "img", "map", "track", "video", "audio"],
    "incrustado": ["embed", "object", "param", "iframe", "picture", "source", "svg", "math"],
    "scripts": ["canvas", "noscript", "script"]
  },
  "acciones": {
    "raiz": "incluir",
    "contenido_raiz": "incluir",
    "seccion": "incluir",
    "bloque_texto": "incluir",
    "texto_en_linea": "aplanar",
    "metadatos": "ignorar",
    "scripts": "ignorar",
    "multimedia": "ignorar",
    "incrustado": "ignorar"
  },
  "otros": "aplanar",
  "textos": true,
  "atributos": "ninguno"
}
```

Conserva la estructura del texto: secciones (`h1`…) y bloques (`p`, `ul`, `li`…) se incluyen; el texto en línea (`a`, `em`, `b`, `br`…) se aplana, de modo que su texto pasa al párrafo; metadatos, scripts y contenido multimedia o incrustado se ignoran, y todo lo demás (tablas, formularios) se aplana. No muestra atributos (`"atributos": "ninguno"`). Con el HTML del enunciado da 13 nodos; con `rico.html`, 20.

![munger-texto con el HTML del enunciado](../ejemplos/imagenes/texto-enunciado.png)

El final de su código generado muestra cómo se escriben los dos parámetros globales:

```go
// AttrMode devuelve el modo de los atributos: «ninguno».
func (Rules) AttrMode() rules.AttrMode { return rules.AttrsNone }

// IncludeText dice si los textos generan nodo.
func (Rules) IncludeText() bool { return true }
```

### `atributos.json` → `munger-atributos`

```json
{
  "nombre": "atributos",
  "descripcion": "Enlaces, recursos y texto con formato, con cada atributo como un nodo hijo de su elemento (href, src, alt…); los bloques se aplanan y se descartan los textos y los scripts",
  "categorias": {
    "raiz": ["html"],
    "metadatos": ["link", "meta", "style", "title", "base"],
    "contenido_raiz": ["head", "body"],
    "texto_en_linea": ["a", "abbr", "b", "bdi", "bdo", "cite", "code", "data", "dfn", "em", "i", "kbd", "mark", "q", "rb", "rp", "rt", "rtc", "ruby", "s", "samp", "small", "span", "sup", "time", "u", "var", "wbr", "br", "strong", "sub"],
    "multimedia": ["area", "img", "map", "track", "video", "audio"],
    "incrustado": ["embed", "object", "param", "iframe", "picture", "source", "svg", "math"],
    "scripts": ["canvas", "noscript", "script"]
  },
  "acciones": {
    "raiz": "incluir",
    "metadatos": "incluir",
    "contenido_raiz": "incluir",
    "texto_en_linea": "incluir",
    "multimedia": "incluir",
    "incrustado": "incluir",
    "scripts": "ignorar"
  },
  "otros": "aplanar",
  "textos": false,
  "atributos": "como_hijos"
}
```

Es el ejemplo de `"atributos": "como_hijos"`: cada atributo es un nodo hijo de su elemento, con la etiqueta `nombre="valor"` y la clase `attribute` en el dato `kind` de los formatos que lo llevan, en lugar de ir dentro de la etiqueta del elemento. Conserva la raíz, `head`, `body`, los metadatos, el texto en línea (`a`, `em`, `b`, `br`…) y el contenido multimedia o incrustado (`img`…); ignora los scripts y aplana todo lo demás, de modo que los elementos conservados cuelgan directamente de `body`. Sin textos (`"textos": false`), el grafo es el esqueleto de enlaces y recursos del documento. Con el HTML del enunciado da 8 nodos, entre ellos `href="http://www.issi.uned.es"` como hijo de `a`; con `rico.html`, 12.

![munger-atributos con rico.html](../ejemplos/imagenes/atributos-rico.png)

### Las cuatro, con la misma entrada

El mismo documento procesado por los cuatro transformadores: solo cambian las reglas; el tokenizer, el parser y los escritores son los mismos.

| Transformador | `enunciado.html` | `rico.html` |
|---|---|---|
| `munger` (`todos.json`) | 18 nodos · [imagen](../ejemplos/imagenes/munger-enunciado.png) · [salidas](../ejemplos/ok/salidas/enunciado/) | 37 nodos · [imagen](../ejemplos/imagenes/munger-rico.png) · [salidas](../ejemplos/ok/salidas/rico/) |
| `munger-tablas` (`tablas.json`) | 10 nodos · [imagen](../ejemplos/imagenes/tablas-enunciado.png) · [salidas](../ejemplos/transformadores/tablas/enunciado/) | 21 nodos · [imagen](../ejemplos/imagenes/tablas-rico.png) · [salidas](../ejemplos/transformadores/tablas/rico/) |
| `munger-texto` (`texto.json`) | 13 nodos · [imagen](../ejemplos/imagenes/texto-enunciado.png) · [salidas](../ejemplos/transformadores/texto/enunciado/) | 20 nodos · [imagen](../ejemplos/imagenes/texto-rico.png) · [salidas](../ejemplos/transformadores/texto/rico/) |
| `munger-atributos` (`atributos.json`) | 8 nodos · [imagen](../ejemplos/imagenes/atributos-enunciado.png) · [salidas](../ejemplos/transformadores/atributos/enunciado/) | 12 nodos · [imagen](../ejemplos/imagenes/atributos-rico.png) · [salidas](../ejemplos/transformadores/atributos/rico/) |

**`enunciado.html`:**

| `munger` | `munger-tablas` | `munger-texto` | `munger-atributos` |
|---|---|---|---|
| ![munger con enunciado.html](../ejemplos/imagenes/munger-enunciado.png) | ![munger-tablas con enunciado.html](../ejemplos/imagenes/tablas-enunciado.png) | ![munger-texto con enunciado.html](../ejemplos/imagenes/texto-enunciado.png) | ![munger-atributos con enunciado.html](../ejemplos/imagenes/atributos-enunciado.png) |

**`rico.html`:**

| `munger` | `munger-tablas` | `munger-texto` | `munger-atributos` |
|---|---|---|---|
| ![munger con rico.html](../ejemplos/imagenes/munger-rico.png) | ![munger-tablas con rico.html](../ejemplos/imagenes/tablas-rico.png) | ![munger-texto con rico.html](../ejemplos/imagenes/texto-rico.png) | ![munger-atributos con rico.html](../ejemplos/imagenes/atributos-rico.png) |

Para reproducirlo:

```
make build transformadores
bin/munger -all salidas/munger ejemplos/ok/rico.html
bin/munger-tablas -all salidas/tablas ejemplos/ok/rico.html
bin/munger-texto -all salidas/texto ejemplos/ok/rico.html
bin/munger-atributos -all salidas/atributos ejemplos/ok/rico.html
```

## Escribir una configuración nueva

1. Crear `config/<nombre>.json`, mejor con `nombre` igual al nombre del fichero (puede estar en otro directorio, pero `make generate` y `make transformadores` solo ven las de `config/`). Por ejemplo, `config/estructura.json`, que muestra solo los elementos, sin textos ni scripts:

   ```json
   {
     "nombre": "estructura",
     "descripcion": "Solo los elementos, sin textos ni scripts",
     "categorias": {"scripts": ["canvas", "noscript", "script"]},
     "acciones": {"scripts": "ignorar"},
     "textos": false
   }
   ```

2. `make transformador CONFIG=config/estructura.json`: genera `transformadores/estructura/` y compila `bin/munger-estructura`.
3. Usarlo como `munger`: `bin/munger-estructura -all salidas ejemplos/ok/rico.html`.
4. Si el transformador se queda en el repositorio, `make test` lo compila y comprueba que su código está al día: que `transformadores/estructura/` es exactamente lo que genera la configuración que nombra su cabecera. Si se cambia la configuración, hay que regenerarlo (`make generate` o el paso 2). Sus salidas no se guardan en `ejemplos/`, donde solo están las de los transformadores del repositorio.

## Errores de configuración

Una configuración errónea se rechaza antes de escribir nada, con un mensaje que indica el fichero, la línea y la columna del primer error; `gen` termina con el código 1. Si un nombre de campo o de categoría se parece a uno válido, el mensaje lo sugiere. Una categoría sin etiquetas no es un error, sino un aviso (`gen: aviso: …: la categoría "x" no tiene etiquetas: no afecta a ningún elemento`).

`error/` tiene un caso por cada error, con su mensaje exacto en el `.txt`; `make test` comprueba que `gen -config config/error/<caso>.json` da exactamente ese mensaje.

| Caso | Posición | Mensaje |
|---|---|---|
| `accion-categoria-inexistente` | 6:5 | la categoría "metadato" de "acciones" no está definida en "categorias": ¿quería decir "metadatos"? |
| `accion-no-cadena` | 4:26 | la acción de la categoría "tablas" debe ser una cadena y es un booleano |
| `accion-no-valida` | 4:26 | acción "borrar" no válida para la categoría "tablas"; las acciones válidas son: incluir, ignorar, aplanar |
| `acciones-no-objeto` | 4:15 | el campo "acciones" debe ser un objeto y es un array |
| `atributos-no-cadena` | 4:16 | el campo "atributos" debe ser una cadena y es null |
| `atributos-no-valido` | 4:16 | modo de atributos "hijos" no válido; los modos válidos son: en_nodo, como_hijos, ninguno |
| `campo-desconocido` | 4:3 | campo "atirbutos" desconocido: ¿quería decir "atributos"? |
| `categoria-no-array` | 4:15 | la categoría "tablas" debe ser un array de etiquetas y es una cadena |
| `categoria-nombre-no-valido` | 4:5 | nombre de categoría "Tablas" no válido: debe empezar por una minúscula (a-z) y seguir con minúsculas, cifras o '_' |
| `categorias-no-objeto` | 3:17 | el campo "categorias" debe ser un objeto y es un array |
| `clave-repetida` | 4:3 | clave "nombre" repetida (ya aparece en 2:3) |
| `descripcion-no-cadena` | 3:18 | el campo "descripcion" debe ser una cadena y es un array |
| `etiqueta-empieza-sin-letra` | 4:23 | etiqueta "2h" no válida en la categoría "seccion": debe empezar por una letra y empieza por '2' |
| `etiqueta-mayusculas` | 4:25 | etiqueta "TR" no válida en la categoría "tablas": el tokenizer HTML pasa los nombres de etiqueta a minúsculas y nunca coincidiría; escriba "tr" |
| `etiqueta-no-cadena` | 4:31 | las etiquetas de la categoría "tablas" deben ser cadenas y esta es un número |
| `etiqueta-no-valida` | 4:25 | etiqueta "t r" no válida en la categoría "tablas": el carácter ' ' (espacio) no se admite; un nombre de etiqueta solo contiene letras, cifras, '-', '_', ':' y '.' |
| `etiqueta-repetida-misma-categoria` | 4:43 | etiqueta "td" repetida en la categoría "tablas" (ya aparece en 4:31) |
| `etiqueta-repetida` | 5:34 | etiqueta "td" repetida: ya está en la categoría "tablas" (4:31) y no puede estar también en "bloque_texto" |
| `etiqueta-vacia` | 4:25 | etiqueta "" no válida en la categoría "tablas": la etiqueta está vacía |
| `falta-categorias` | 1:1 | falta el campo obligatorio "categorias" |
| `falta-nombre` | 1:1 | falta el campo obligatorio "nombre" |
| `json-mal-formado` | 4:36 | coma sobrante: tras ',' se esperaba otra clave y se encontró '}' |
| `nombre-con-guion-inicial` | 2:13 | nombre "-tablas" no válido: no puede empezar ni terminar por '-' |
| `nombre-ignorado-por-go` | 2:13 | nombre "testdata" no válido: la orden go no incluye un directorio transformadores/testdata en ./..., y el transformador quedaría fuera de las pruebas y de make dist |
| `nombre-no-cadena` | 2:13 | el campo "nombre" debe ser una cadena y es un número |
| `nombre-no-valido` | 2:13 | nombre "Tablas" no válido: el carácter 'T' no se admite; se usa como nombre de directorio y de binario y solo puede contener minúsculas (a-z), cifras y '-' |
| `nombre-reservado` | 2:13 | nombre "con" no válido: es un nombre reservado en Windows y no podría crearse el directorio transformadores/con |
| `nombre-vacio` | 2:13 | el campo "nombre" no puede estar vacío: da nombre al directorio transformadores/<nombre> y al binario munger-<nombre> |
| `otros-no-cadena` | 4:12 | el campo "otros" debe ser una cadena y es un booleano |
| `otros-no-valido` | 4:12 | acción "include" no válida en el campo "otros"; las acciones válidas son: incluir, ignorar, aplanar |
| `raiz-no-objeto` | 1:1 | la configuración debe ser un objeto JSON ({ … }) y es un array |
| `textos-no-booleano` | 4:13 | el campo "textos" debe ser true o false y es una cadena |
