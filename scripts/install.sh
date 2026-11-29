#!/usr/bin/env bash
# Installs ambivox with Docker and manages it afterwards.
#
#   curl -fsSL https://raw.githubusercontent.com/whispem/ambivox/main/scripts/install.sh | bash
#
# The installation lives in ~/ambivox (AMBIVOX_DIR), with a copy of this script
# named ambivox: ~/ambivox/ambivox start, stop, status, logs, address, update,
# uninstall. AMBIVOX_PROFILE picks the models (light, balanced or quality).
set -euo pipefail

VERSION="0.9"
DIR="${AMBIVOX_DIR:-$HOME/ambivox}"
SOURCE="${AMBIVOX_SOURCE:-https://raw.githubusercontent.com/whispem/ambivox/$VERSION}"
PORT=8443

bold() { printf '\033[1m%s\033[0m\n' "$*"; }
step() { printf '\n\033[1m%s\033[0m\n' "$*"; }
die() {
  printf '\n\033[1;31m%s\033[0m\n' "$*" >&2
  exit 1
}

compose() { docker compose --project-directory "$DIR" -f "$DIR/compose.yaml" "$@"; }

check_docker() {
  if ! command -v docker >/dev/null 2>&1; then
    case "$(uname -s)" in
      Darwin) die "ambivox runs in Docker, which is not installed. Install Docker Desktop from https://www.docker.com/products/docker-desktop/, open it once, then run this again." ;;
      *) die "ambivox runs in Docker, which is not installed. Install it with your package manager or from https://docs.docker.com/engine/install/, then run this again." ;;
    esac
  fi
  local problem
  if ! problem="$(docker info 2>&1 >/dev/null)"; then
    case "$problem" in
      *ermission*) die "Docker is installed, but this user may not use it. Add yourself to the docker group (sudo usermod -aG docker \$USER), log out and back in, then run this again." ;;
      *) die "Docker is installed but not running. Start Docker Desktop (or the docker service), wait until it is ready, then run this again." ;;
    esac
  fi
  docker compose version >/dev/null 2>&1 || die "This Docker has no 'docker compose'. Update Docker, then run this again."
}

detect_address() {
  local address="" interface
  case "$(uname -s)" in
    Darwin)
      interface="$(route -n get default 2>/dev/null | awk '/interface:/ { print $2 }')"
      [ -n "$interface" ] && address="$(ipconfig getifaddr "$interface" 2>/dev/null || true)"
      [ -z "$address" ] && address="$(ipconfig getifaddr en0 2>/dev/null || true)"
      ;;
    *)
      address="$(ip -4 route get 192.0.2.1 2>/dev/null | awk '{ for (i = 1; i < NF; i++) if ($i == "src") print $(i + 1) }' || true)"
      [ -z "$address" ] && address="$(hostname -I 2>/dev/null | awk '{ print $1 }' || true)"
      ;;
  esac
  printf '%s' "$address"
}

ask_address() {
  local address
  address="$(detect_address)"
  if [ -n "$address" ]; then
    printf '%s' "$address"
    return
  fi
  [ -r /dev/tty ] || die "Could not find this machine's address on the network. Run again with AMBIVOX_HOST=192.168.x.y set to it."
  printf 'This machine'"'"'s address on the network (for instance 192.168.1.20): ' >/dev/tty
  read -r address </dev/tty
  [ -n "$address" ] || die "No address given."
  printf '%s' "$address"
}

setting() { { [ -f "$DIR/.env" ] && sed -n "s/^$1=//p" "$DIR/.env" | tail -n 1; } || true; }

write_setting() {
  local name="$1" value="$2"
  touch "$DIR/.env"
  grep -v "^$name=" "$DIR/.env" >"$DIR/.env.new" || true
  printf '%s=%s\n' "$name" "$value" >>"$DIR/.env.new"
  mv "$DIR/.env.new" "$DIR/.env"
}

wait_until_ready() {
  local host="$1" tries=0
  printf 'Waiting for ambivox to start'
  until curl -fsk --max-time 2 "https://$host:$PORT/readyz" >/dev/null 2>&1; do
    tries=$((tries + 1))
    if [ "$tries" -ge 300 ]; then
      printf '\n'
      die "ambivox did not become ready within 10 minutes. '$DIR/ambivox logs' shows what it is doing."
    fi
    printf '.'
    sleep 2
  done
  printf ' ready.\n'
}

announce() {
  local host="$1"
  step "ambivox is running."
  printf '\nOpen this address on any phone or computer on the same network:\n\n'
  bold "    https://$host:$PORT"
  printf '\nThe browser warns once that it does not know the certificate: choose\n'
  printf 'Advanced then Proceed (Chrome), or Show Details then visit this website\n'
  printf '(Safari). Then choose Start a call and send the link to the other person.\n'
  printf '\nManage it with %s/ambivox start, stop, status, logs, address, update or uninstall.\n' "$DIR"
}

install() {
  bold "Installing ambivox $VERSION in $DIR"
  check_docker

  step "1/4  Fetching ambivox"
  mkdir -p "$DIR"
  curl -fsSL "$SOURCE/compose.yaml" -o "$DIR/compose.yaml.new" || die "Could not download $SOURCE/compose.yaml."
  curl -fsSL "$SOURCE/scripts/install.sh" -o "$DIR/ambivox.new" || die "Could not download $SOURCE/scripts/install.sh."
  mv "$DIR/compose.yaml.new" "$DIR/compose.yaml"
  mv "$DIR/ambivox.new" "$DIR/ambivox"
  chmod +x "$DIR/ambivox"

  local host="${AMBIVOX_HOST:-}"
  [ -n "$host" ] || host="$(ask_address)"
  local profile="${AMBIVOX_PROFILE:-$(setting AMBIVOX_PROFILE)}"
  write_setting AMBIVOX_HOST "$host"
  write_setting AMBIVOX_VERSION "$VERSION"
  write_setting AMBIVOX_PROFILE "${profile:-balanced}"
  printf 'Address on the network: %s, models: %s\n' "$host" "${profile:-balanced}"

  step "2/4  Downloading the programs"
  compose --profile setup pull || die "Could not download the ambivox images. Check the Internet connection and run this again."

  step "3/4  Preparing the speech models"
  printf 'This downloads a few gigabytes the first time and can take a while; it is\n'
  printf 'only needed once, and running it again skips what is already there.\n\n'
  compose run --rm models || die "Preparing the models failed. Run this again: it picks up where it stopped."

  step "4/4  Starting"
  compose up -d || die "Could not start ambivox. '$DIR/ambivox logs' shows why."
  wait_until_ready "$host"
  announce "$host"
}

need_install() { [ -f "$DIR/compose.yaml" ] || die "ambivox is not installed in $DIR."; }

main() {
  case "${1:-install}" in
    install) install ;;
    start)
      need_install
      compose up -d
      wait_until_ready "$(setting AMBIVOX_HOST)"
      announce "$(setting AMBIVOX_HOST)"
      ;;
    stop) need_install && compose down ;;
    status) need_install && compose ps ;;
    logs) need_install && compose logs --tail 100 -f ;;
    address)
      need_install
      local host="${2:-$(ask_address)}"
      write_setting AMBIVOX_HOST "$host"
      compose up -d
      wait_until_ready "$host"
      announce "$host"
      ;;
    update)
      need_install
      exec bash -c "curl -fsSL '${AMBIVOX_SOURCE:-https://raw.githubusercontent.com/whispem/ambivox/main}/scripts/install.sh' | AMBIVOX_DIR='$DIR' bash"
      ;;
    uninstall)
      need_install
      if [ -r /dev/tty ]; then
        printf 'This removes ambivox, its models and its data from this machine. Type yes to go on: ' >/dev/tty
        local answer
        read -r answer </dev/tty
        [ "$answer" = yes ] || die "Nothing removed."
      fi
      compose --profile setup down --volumes --rmi all
      rm -rf "$DIR"
      bold "ambivox, its models and its data are removed."
      ;;
    *) die "Unknown command: $1 (expected install, start, stop, status, logs, address, update or uninstall)" ;;
  esac
}

main "$@"
