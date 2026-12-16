# syntax=docker/dockerfile:1
# Nothing here needs build content beyond env vars: the kit's own install
# step (pip install requests) stays a lifecycle install hook, and the
# instance URL is user-configurable (host/port/scheme args), which a static
# ENV can't express -- see n8n.yaml's header comment. The only thing this
# recipe contributes is the NO_PROXY hosts v2 carried in
# `environment.variables`.
FROM scratch

# NO_PROXY is appended to rather than set as image ENV, because the base may
# set it too, and two kits setting one variable to different values refuse
# to compose. Each host is added once, so a nested login shell does not grow
# the list.
COPY <<'EOF' /etc/profile.d/n8n-env.sh
for _n8n_host in localhost 127.0.0.1 host.docker.internal; do
  case ",${NO_PROXY:-}," in
    *",$_n8n_host,"*) ;;
    *) NO_PROXY="${NO_PROXY:+$NO_PROXY,}$_n8n_host" ;;
  esac
done
unset _n8n_host
export NO_PROXY
export no_proxy="$NO_PROXY"
EOF
