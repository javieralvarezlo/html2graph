# Imagen de un transformador de html2graph, para usarlo sin instalar Go.
#
#   docker build -t munger .                                               munger
#   docker build --build-arg CONFIG=config/tablas.json -t munger-tablas .  el transformador de esa configuración
#   docker run --rm -v "$PWD:/datos" munger -all salidas ejemplos/ok/rico.html
#
# En Linux, añadiendo --user "$(id -u):$(id -g)" a docker run, los ficheros
# que escribe el programa son del usuario y no de root.
#
# Se construye en dos etapas: la primera, con Go, compila el programa (y, si se
# indica CONFIG, antes genera el transformador con gen); la segunda es una
# imagen vacía que solo contiene el ejecutable, de unos pocos MB. Las órdenes
# para cada sistema están en el README.

# Etapa 1: compilación.
FROM golang:1.27-bookworm AS compilacion

# GOTOOLCHAIN=local: usa el Go de la imagen y no intenta descargar otro.
# CGO_ENABLED=0: ejecutable estático, que funciona en una imagen vacía.
ENV GOTOOLCHAIN=local CGO_ENABLED=0

WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
COPY config ./config
COPY transformadores ./transformadores

# Sin CONFIG se compila munger. Con CONFIG, gen lee la configuración y
# escribe el código del transformador en imagen/, y se compila igual que
# munger; un error en la configuración detiene la construcción con el
# mensaje de gen.
ARG CONFIG=
RUN if [ -z "$CONFIG" ]; then \
      go build -trimpath -ldflags="-s -w" -o /programa ./cmd/munger; \
    else \
      go run ./cmd/gen -config "$CONFIG" -o imagen \
      && go build -trimpath -ldflags="-s -w" -o /programa ./imagen; \
    fi

# Etapa 2: solo el ejecutable.
FROM scratch
COPY --from=compilacion /programa /programa

# La carpeta del usuario se monta en /datos, y las rutas de las órdenes son
# relativas a ella. Sin argumentos, el programa muestra su ayuda.
WORKDIR /datos
ENTRYPOINT ["/programa"]
CMD ["-h"]
