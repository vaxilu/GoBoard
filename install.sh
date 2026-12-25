#!/bin/bash
# Install or upgrade GoBoard. An existing /etc/goboard/goboard.env means upgrade.

set -euo pipefail

REPO=https://github.com/vaxilu/GoBoard
BIN_DIR=/usr/local/goboard
CONF=/etc/goboard/goboard.env
UNIT=/etc/systemd/system/goboard.service

die() {
    echo "Error: $*" >&2
    exit 1
}

confirm() {
    local answer
    read -rp "$1 [y/N]: " answer
    [[ $answer == [yY] || $answer == [yY][eE][sS] ]]
}

# ask <variable> <prompt> <pattern>: the current value of the variable is the default
ask() {
    local answer
    while true; do
        read -rp "$2${!1:+ [${!1}]}: " answer
        answer=${answer:-${!1}}
        [[ $answer =~ $3 ]] && break
        echo "Invalid value, please try again."
    done
    printf -v "$1" %s "$answer"
}

ask_password() {
    while true; do
        IFS= read -rsp "MySQL password: " db_password
        echo
        # The configuration file is read by both systemd and sh, which treat these two differently
        [[ $db_password && $db_password != *[\'\\]* ]] && break
        echo "The password must not be empty or contain ' or \\."
    done
}

# Unpack next to the target: /tmp may be mounted noexec
download() {
    local arch
    case $(uname -m) in
        x86_64 | amd64) arch=amd64 ;;
        aarch64 | arm64) arch=arm64 ;;
        *) die "unsupported architecture $(uname -m), only amd64 and arm64 are supported" ;;
    esac
    tmp=$(mktemp -d /usr/local/.goboard.XXXXXX)
    trap 'rm -rf "$tmp"' EXIT
    chmod 755 "$tmp"
    echo "Downloading GoBoard ($arch)..."
    curl -fL --retry 3 -o "$tmp/goboard.tar.gz" "$REPO/releases/latest/download/goboard-linux-$arch.tar.gz" ||
        die "download failed, check that this server can reach GitHub"
    tar -xzf "$tmp/goboard.tar.gz" -C "$tmp"
    new_version=$("$tmp/goboard/goboard" version)
}

# with_conf <file> <command...>: run a command with the settings in the file
with_conf() (
    set -a
    . "$1"
    shift
    "$@"
)

write_conf() {
    local host=$db_host line secret
    [[ $host == *:* ]] && host="[$host]"
    secret=$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')
    while IFS= read -r line; do
        case $line in
            GOBOARD_JWT_SECRET=*) line="GOBOARD_JWT_SECRET=$secret" ;;
            GOBOARD_DSN=*) line="GOBOARD_DSN='$db_user:$db_password@tcp($host:$db_port)/$db_name'" ;;
        esac
        printf '%s\n' "$line"
    done <"$tmp/goboard/goboard.env" >"$tmp/goboard.env"
}

# Replace only the released files, the directory may also hold files of the user
install_files() {
    local file
    mkdir -p "$BIN_DIR"
    for file in "$tmp"/goboard/*; do
        rm -rf "${BIN_DIR:?}/${file##*/}"
        mv "$file" "$BIN_DIR/"
    done
    [[ -e $UNIT ]] || install -m 644 "$BIN_DIR/goboard.service" "$UNIT"
}

start_service() {
    local listen
    listen=$(with_conf "$CONF" sh -c 'echo "${GOBOARD_LISTEN:-127.0.0.1:8080}"')
    [[ $listen == :* ]] && listen=127.0.0.1$listen
    systemctl daemon-reload
    systemctl enable --quiet goboard
    systemctl restart goboard
    echo "Waiting for GoBoard to start..."
    for _ in {1..60}; do
        sleep 1
        if ! systemctl is-active --quiet goboard; then
            journalctl -u goboard -n 20 --no-pager >&2
            die "GoBoard failed to start, see the log above"
        fi
        # Another program may be using the port, so check the content as well
        if curl -s --noproxy '*' --max-time 5 "http://$listen/api/v1/user/config" | grep -q '"registration_enabled"'; then
            return
        fi
    done
    die "GoBoard is running but not ready yet, it may still be updating the database. Follow the log with: journalctl -u goboard -f"
}

fresh_install() {
    local db_host=127.0.0.1 db_port=3306 db_name=goboard db_user=goboard db_password='' email='' output password

    [[ ! -e $BIN_DIR && ! -e $UNIT ]] ||
        die "$CONF is missing, but $BIN_DIR or $UNIT exists. Restore the configuration file to upgrade, or move them away to install again"

    cat <<'EOF'
GoBoard needs MySQL 8.0.19 or later. MariaDB is not supported.
If MySQL is not installed yet, install it first, then create a database and a user:

  CREATE DATABASE goboard CHARACTER SET utf8mb4;
  CREATE USER 'goboard'@'localhost' IDENTIFIED BY 'your-password';
  GRANT ALL ON goboard.* TO 'goboard'@'localhost';

If MySQL runs on another server, replace localhost with the IP address of this server.

EOF
    confirm "Are the database and the user ready?" || {
        echo "Nothing was changed. Run this script again when they are ready."
        exit 0
    }

    while true; do
        echo
        ask db_host "MySQL host" '^[A-Za-z0-9.:_-]+$'
        ask db_port "MySQL port" '^[0-9]{1,5}$'
        ask db_name "Database name" '^[A-Za-z0-9_-]+$'
        ask db_user "MySQL user" "^[^[:space:]:'\\\\]+\$"
        ask_password
        ask email "Administrator email" '^[^[:space:]@]+@[^[:space:]@]+$'
        echo

        [[ ${tmp:-} ]] || download
        (umask 077 && write_conf)
        echo "Creating the tables and the administrator..."
        # Prints the password after a Chinese label
        if output=$(with_conf "$tmp/goboard.env" "$tmp/goboard/goboard" create-admin "$email") &&
            password=$(grep -oE '[A-Z2-7]{26}' <<<"$output"); then
            break
        fi
        echo "Could not set up the database, see the message above. Please check the values and enter them again."
    done

    # Shown right away: the password cannot be read again if a later step fails
    echo
    echo "Administrator email:    $email"
    echo "Administrator password: $password"
    echo "Save this password now, it is not shown again."
    echo

    id goboard >/dev/null 2>&1 || useradd --system --shell /usr/sbin/nologin goboard
    install -D -o root -g goboard -m 640 "$tmp/goboard.env" "$CONF"
    install_files
    start_service

    cat <<EOF

GoBoard $new_version is installed and running.

Admin path:    $(with_conf "$CONF" "$BIN_DIR/goboard" admin-path)
Listening on:  127.0.0.1:8080
Configuration: $CONF
Log:           journalctl -u goboard -f

Next, set up a reverse proxy with HTTPS: $REPO#3-set-up-https
EOF
}

upgrade() {
    local old_version backup_dir
    old_version=$("$BIN_DIR/goboard" version 2>/dev/null) || old_version=unknown
    download
    echo "Upgrading GoBoard: $old_version -> $new_version"

    backup_dir=$(with_conf "$CONF" sh -c 'echo "${GOBOARD_BACKUP_DIR:-}"')
    if [[ $backup_dir ]]; then
        echo "Backing up the database to $backup_dir..."
        with_conf "$CONF" runuser -u goboard -- "$tmp/goboard/goboard" backup ||
            die "backup failed, GoBoard was not upgraded"
    else
        echo "GOBOARD_BACKUP_DIR is not set, so the database cannot be backed up automatically."
        confirm "Have you backed up the database yourself?" || die "GoBoard was not upgraded"
    fi

    systemctl stop goboard 2>/dev/null || true
    install_files
    start_service
    echo
    echo "GoBoard $new_version is running."
}

main() {
    [[ $EUID -eq 0 ]] || die "please run this script as root"
    [[ -d /run/systemd/system ]] || die "only systems running systemd are supported"
    [[ -t 0 ]] || die "please run this script in a terminal: bash <(curl -Ls https://raw.githubusercontent.com/vaxilu/GoBoard/main/install.sh)"
    if [[ -e $CONF ]]; then
        upgrade
    else
        fresh_install
    fi
}

main
