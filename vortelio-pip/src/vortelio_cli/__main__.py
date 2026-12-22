"""Launcher: locate bundled vortelio binary, exec with passed args."""
from __future__ import annotations

import hashlib
import tempfile
import os
import platform
import shutil
import stat
import subprocess
import sys
import urllib.request
from pathlib import Path

VERSION = "0.4.11"
RELEASE_BASE = os.environ.get(
    "VORTELIO_RELEASE_BASE",
    f"https://github.com/metiutek/Vortelio/releases/download/v{VERSION}",
)

BIN_DIR = Path(__file__).parent / "bin"


def _binary_name() -> str:
    sysname = platform.system().lower()
    arch = platform.machine().lower()
    arch = {"x86_64": "amd64", "amd64": "amd64", "arm64": "arm64", "aarch64": "arm64"}.get(arch, arch)
    if sysname.startswith("win"):
        return f"vortelio-windows-{arch}.exe"
    if sysname == "darwin":
        return f"vortelio-darwin-{arch}"
    return f"vortelio-linux-{arch}"


def _cache_dir() -> Path:
    base = os.environ.get("XDG_CACHE_HOME") or (Path.home() / ".cache")
    d = Path(base) / "vortelio" / VERSION
    d.mkdir(parents=True, exist_ok=True)
    return d


def _download(url: str, dest: Path) -> None:
    print(f"vortelio: downloading {url}", file=sys.stderr)
    manifest = url.rsplit("/", 1)[0] + "/SHA256SUMS.txt"
    with urllib.request.urlopen(manifest, timeout=30) as response:
        entries = response.read(65536).decode("ascii").splitlines()
    expected = next((fields[0] for fields in map(str.split, entries)
                     if len(fields) == 2 and fields[1] == dest.name), None)
    if not expected:
        raise ValueError(f"No SHA-256 for {dest.name}")
    digest = hashlib.sha256()
    with tempfile.TemporaryDirectory(dir=dest.parent) as stage:
        tmp = Path(stage) / dest.name
        with urllib.request.urlopen(url, timeout=60) as response, tmp.open("wb") as out:
            while chunk := response.read(256 * 1024):
                digest.update(chunk)
                out.write(chunk)
        if digest.hexdigest() != expected.lower():
            raise ValueError(f"SHA-256 mismatch for {dest.name}")
        if os.name != "nt":
            tmp.chmod(0o755)
        tmp.replace(dest)


def _resolve_binary() -> Path:
    name = _binary_name()
    cached = _cache_dir() / name
    bundled = BIN_DIR / name
    # IMPORTANT: always run the binary from the cache dir, never directly from the
    # package inside the uv venv. A running server keeps the exe open; if that exe
    # lived in the venv, the next `uv tool install/uninstall` could not replace it
    # ("Access denied") and would leave a half-removed install
    # (ModuleNotFoundError: vortelio_cli). The cache is version-scoped and outside
    # the venv, so the venv is never locked.
    if not cached.exists():
        if bundled.exists():
            try:
                cached.parent.mkdir(parents=True, exist_ok=True)
                with tempfile.TemporaryDirectory(dir=cached.parent) as stage:
                    tmp = Path(stage) / name
                    shutil.copy2(bundled, tmp)
                    if os.name != "nt":
                        tmp.chmod(tmp.stat().st_mode | stat.S_IXUSR)
                    tmp.replace(cached)
            except Exception:
                return bundled  # fall back to in-package binary
        else:
            url = f"{RELEASE_BASE}/{name}"
            try:
                _download(url, cached)
            except Exception as e:
                sys.stderr.write(
                    f"vortelio: no bundled binary for this platform ({name}) and "
                    f"download failed: {e}\nSet VORTELIO_RELEASE_BASE or place a binary at {bundled}\n"
                )
                sys.exit(1)
    return cached


def _prune_old_cache() -> None:
    """Remove cached binaries from previous versions so updates don't pile up
    38MB folders forever. Best-effort: a still-running old server keeps its exe
    locked, so that folder is skipped and cleaned on a later run."""
    try:
        base = _cache_dir().parent  # ~/.cache/vortelio
        for child in base.iterdir():
            parts = child.name.split(".")
            if (len(parts) == 3 and all(p.isdecimal() for p in parts)
                    and tuple(map(int, parts)) < tuple(map(int, VERSION.split(".")))
                    and child.is_dir() and not child.is_symlink()):
                shutil.rmtree(child, ignore_errors=True)
    except Exception:
        pass


def _blocked_by_policy(err: OSError) -> bool:
    if getattr(err, "winerror", None) == 4551:
        return True
    msg = str(err).lower()
    return "criterio di controllo" in msg or "application control" in msg or "blocked" in msg


def _explain_policy_block(binary: Path) -> None:
    sys.stderr.write(
        "\n"
        "⚠ Windows ha bloccato l'avvio di Vortelio (Smart App Control / criterio di\n"
        "controllo applicazioni). Il binario non è ancora firmato digitalmente.\n\n"
        "Verifica la provenienza del file e usa una versione firmata.\n"
        "Su un PC aziendale contatta il supporto IT.\n\n"
        f"Eseguibile bloccato:\n  {binary}\n\n"
        "In alternativa, scarica e avvia l'exe dalle Release:\n"
        "  https://github.com/metiutek/Vortelio/releases/latest\n"
    )


def main() -> int:
    binary = _resolve_binary()
    _prune_old_cache()
    args = sys.argv[1:]
    try:
        if os.name == "nt":
            # `gui` just starts a detached background server and opens a window,
            # then it's done. Launch it fully detached and exit immediately, so
            # this python process (which lives in the uv venv) doesn't linger and
            # lock the venv — a lingering launcher is what made `uv tool install`
            # fail with "Access denied" and corrupt the install.
            if args[:1] == ["gui"]:
                DETACHED_PROCESS = 0x00000008
                CREATE_NEW_PROCESS_GROUP = 0x00000200
                subprocess.Popen(
                    [str(binary), *args],
                    creationflags=DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP,
                    close_fds=True,
                )
                return 0
            return subprocess.call([str(binary), *args])
        os.execv(str(binary), [str(binary), *args])
        return 0  # unreachable
    except OSError as e:
        if _blocked_by_policy(e):
            _explain_policy_block(binary)
            return 1
        raise


if __name__ == "__main__":
    sys.exit(main())
