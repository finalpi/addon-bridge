"""Build standalone desktop/CLI archives and platform installers. Requires Go and Python 3."""
import argparse
import hashlib
import os
import pathlib
import plistlib
import shutil
import subprocess
import sys
import tarfile
import tempfile
import zipfile

ROOT = pathlib.Path(__file__).resolve().parent
DIST = ROOT / "dist"
INSTALLER_DIR = ROOT / "installer"
TARGETS = [(system, arch) for system in ("windows", "linux", "darwin")
           for arch in ("amd64", "arm64")]


def normalize_version(raw: str) -> tuple[str, str]:
    clean = (raw or "0.5.1").strip()
    if clean.startswith(("v", "V")):
        clean = clean[1:]
    if not clean:
        clean = "0.5.1"
    return clean, f"v{clean}"


def find_iscc() -> pathlib.Path | None:
    which = shutil.which("iscc") or shutil.which("ISCC")
    if which:
        return pathlib.Path(which)
    for candidate in (
        pathlib.Path(r"C:\Program Files (x86)\Inno Setup 6\ISCC.exe"),
        pathlib.Path(r"C:\Program Files\Inno Setup 6\ISCC.exe"),
    ):
        if candidate.is_file():
            return candidate
    return None


def build_macos_icns(icon_png: pathlib.Path, out_icns: pathlib.Path) -> bool:
    if sys.platform != "darwin" or not icon_png.is_file():
        return False
    if not shutil.which("sips") or not shutil.which("iconutil"):
        return False
    with tempfile.TemporaryDirectory() as tmp:
        iconset = pathlib.Path(tmp) / "AddonBridge.iconset"
        iconset.mkdir()
        sizes = [
            (16, "icon_16x16.png"),
            (32, "icon_16x16@2x.png"),
            (32, "icon_32x32.png"),
            (64, "icon_32x32@2x.png"),
            (128, "icon_128x128.png"),
            (256, "icon_128x128@2x.png"),
            (256, "icon_256x256.png"),
            (512, "icon_256x256@2x.png"),
        ]
        for px, filename in sizes:
            subprocess.run(
                ["sips", "-z", str(px), str(px), str(icon_png), "--out", str(iconset / filename)],
                check=True,
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
            )
        subprocess.run(["iconutil", "-c", "icns", str(iconset), "-o", str(out_icns)], check=True)
        return out_icns.is_file()


def create_macos_app(app_dir: pathlib.Path, binary_bytes: bytes, raw_version: str) -> None:
    contents = app_dir / "Contents"
    macos_dir = contents / "MacOS"
    resources_dir = contents / "Resources"
    macos_dir.mkdir(parents=True, exist_ok=True)
    resources_dir.mkdir(parents=True, exist_ok=True)
    exe_path = macos_dir / "AddonBridge"
    exe_path.write_bytes(binary_bytes)
    exe_path.chmod(0o755)
    plist_data = {
        "CFBundleExecutable": "AddonBridge",
        "CFBundleIdentifier": "local.addonbridge.desktop",
        "CFBundleName": "AddonBridge",
        "CFBundleDisplayName": "AddonBridge",
        "CFBundleVersion": raw_version,
        "CFBundleShortVersionString": raw_version,
        "CFBundlePackageType": "APPL",
        "LSUIElement": True,
    }
    icns_path = resources_dir / "AddonBridge.icns"
    if build_macos_icns(INSTALLER_DIR / "addonbridge-256.png", icns_path):
        plist_data["CFBundleIconFile"] = "AddonBridge"
    (contents / "Info.plist").write_bytes(plistlib.dumps(plist_data))


def build_windows_installer(arch: str, folder: pathlib.Path, raw_version: str, require: bool) -> None:
    iscc = find_iscc()
    if iscc is None:
        if require:
            raise RuntimeError("Inno Setup (ISCC.exe) not found")
        print(f"Skipping Windows installer for {arch}: ISCC.exe not found", flush=True)
        return
    iss_path = INSTALLER_DIR / "addonbridge.iss"
    cmd = [
        str(iscc),
        f"/DMyAppVersion={raw_version}",
        f"/DMyAppArch={arch}",
        f"/DMySourceDir={folder}",
        f"/DMyOutputDir={DIST}",
        f"/DMyOutputBaseFilename=AddonBridge-Setup-windows-{arch}",
    ]
    zh_isl = iscc.parent / "Languages" / "ChineseSimplified.isl"
    if zh_isl.is_file():
        cmd.append("/DHasChineseSimplified=1")
    cmd.append(str(iss_path))
    subprocess.run(cmd, cwd=ROOT, check=True)
    print(f"Built Windows installer for {arch}", flush=True)


def build_macos_dmgs(raw_version: str, tag_version: str) -> None:
    if sys.platform != "darwin":
        raise RuntimeError("macOS DMG creation requires macOS (hdiutil)")
    DIST.mkdir(exist_ok=True)
    ldflags = f"-s -w -X main.appVersion={tag_version}"
    for arch in ("amd64", "arm64"):
        with tempfile.TemporaryDirectory() as tmp:
            stage = pathlib.Path(tmp) / f"dmg-stage-{arch}"
            stage.mkdir(parents=True)
            bin_path = pathlib.Path(tmp) / f"bin-addonbridge-{arch}"
            env = dict(os.environ, GOOS="darwin", GOARCH=arch, CGO_ENABLED="0")
            subprocess.run(
                ["go", "build", "-trimpath", f"-ldflags={ldflags}", "-o", str(bin_path), "."],
                cwd=ROOT,
                env=env,
                check=True,
            )
            create_macos_app(stage / "AddonBridge.app", bin_path.read_bytes(), raw_version)
            os.symlink("/Applications", stage / "Applications")
            for doc in ("README.md", "README.zh-CN.md"):
                shutil.copy2(ROOT / doc, stage / doc)
            dmg_path = DIST / f"AddonBridge-darwin-{arch}.dmg"
            if dmg_path.exists():
                dmg_path.unlink()
            subprocess.run(
                [
                    "hdiutil", "create",
                    "-volname", "AddonBridge",
                    "-srcfolder", str(stage),
                    "-ov",
                    "-format", "UDZO",
                    str(dmg_path),
                ],
                check=True,
            )
            print(f"Built {dmg_path.name}", flush=True)


def write_checksums() -> None:
    DIST.mkdir(exist_ok=True)
    patterns = (
        "addonbridge-*.zip",
        "addonbridge-*.tar.gz",
        "AddonBridge-Setup-*.exe",
        "AddonBridge-*.dmg",
    )
    packages = []
    for pat in patterns:
        packages.extend(DIST.glob(pat))
    packages = sorted(set(packages), key=lambda p: p.name.lower())
    (DIST / "SHA256SUMS.txt").write_text(
        "".join(
            hashlib.sha256(file.read_bytes()).hexdigest() + "  " + file.name + "\n"
            for file in packages
        ),
        encoding="utf-8",
    )
    print(f"Wrote SHA256SUMS.txt ({len(packages)} files)", flush=True)


def build_all(raw_version: str, tag_version: str, require_installer: bool) -> None:
    DIST.mkdir(exist_ok=True)
    base_ldflags = f"-s -w -X main.appVersion={tag_version}"
    for system, arch in TARGETS:
        folder = DIST / "build" / f"{system}-{arch}"
        resolved = folder.resolve()
        if resolved.parent != (DIST / "build").resolve() or folder.is_symlink():
            raise RuntimeError("Build directory is outside the release workspace")
        if folder.exists():
            shutil.rmtree(resolved)
        folder.mkdir(parents=True, exist_ok=True)
        env = dict(os.environ, GOOS=system, GOARCH=arch, CGO_ENABLED="0")
        cli = folder / ("addonbridge-cli.exe" if system == "windows" else "addonbridge")
        subprocess.run(
            ["go", "build", "-trimpath", f"-ldflags={base_ldflags}", "-o", str(cli), "."],
            cwd=ROOT,
            env=env,
            check=True,
        )
        if system == "windows":
            subprocess.run(
                ["go", "build", "-trimpath", f"-ldflags={base_ldflags} -H windowsgui",
                 "-o", str(folder / "AddonBridge.exe"), "."],
                cwd=ROOT,
                env=env,
                check=True,
            )
        elif system == "darwin":
            create_macos_app(folder / "AddonBridge.app", cli.read_bytes(), raw_version)
        for name in ("README.md", "README.zh-CN.md", "validation.json"):
            (folder / name).write_bytes((ROOT / name).read_bytes())
        files = sorted(p for p in folder.rglob("*") if p.is_file())
        if system == "windows":
            with zipfile.ZipFile(DIST / f"addonbridge-{system}-{arch}.zip", "w", zipfile.ZIP_DEFLATED) as archive:
                for file in files:
                    archive.write(file, file.relative_to(folder))
            build_windows_installer(arch, folder, raw_version, require_installer)
        else:
            with tarfile.open(DIST / f"addonbridge-{system}-{arch}.tar.gz", "w:gz") as archive:
                for file in files:
                    info = archive.gettarinfo(str(file), str(file.relative_to(folder)))
                    info.mode = 0o755 if file.name in ("addonbridge", "AddonBridge") else 0o644
                    with file.open("rb") as stream:
                        archive.addfile(info, stream)
        print(f"Built {system}-{arch}", flush=True)

    with zipfile.ZipFile(DIST / "addonbridge-source.zip", "w", zipfile.ZIP_DEFLATED) as archive:
        source_files = list(ROOT.iterdir()) + list((ROOT / "ui").iterdir())
        if INSTALLER_DIR.is_dir():
            source_files += list(INSTALLER_DIR.iterdir())
        for file in source_files:
            if file.is_file() and (
                file.parent.name in ("ui", "installer")
                or file.suffix in (".go", ".mod", ".sum", ".md", ".py")
                or file.name in ("install_windows.ps1", "validation.json", ".gitignore")
            ):
                archive.write(file, "addon-bridge/" + str(file.relative_to(ROOT)))

    write_checksums()


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--version", default=os.environ.get("ADDONBRIDGE_VERSION", "0.5.1"))
    parser.add_argument("--require-installer", action="store_true")
    parser.add_argument("--macos-dmg-only", action="store_true")
    parser.add_argument("--checksums-only", action="store_true")
    args = parser.parse_args()

    raw_version, tag_version = normalize_version(args.version)
    if args.checksums_only:
        write_checksums()
    elif args.macos_dmg_only:
        build_macos_dmgs(raw_version, tag_version)
    else:
        build_all(raw_version, tag_version, args.require_installer)


if __name__ == "__main__":
    main()
