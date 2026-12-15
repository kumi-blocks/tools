import re
import sys
from pathlib import Path


def set_version(pom: Path, version: str) -> None:
    text = pom.read_text()
    parent = re.search(r"<parent>.*?</parent>", text, re.S)
    start = parent.end() if parent else text.index("<project")
    artifact = re.compile(r"(<artifactId>[^<]*</artifactId>)(\s*)").search(text, start)
    if not artifact:
        sys.exit(f"{pom}: no project artifactId")
    rest = text[artifact.end():]
    own = re.match(r"<version>[^<]*</version>", rest)
    indent = artifact.group(2) or "\n  "
    if own:
        text = text[: artifact.end()] + f"<version>{version}</version>" + rest[own.end():]
    else:
        text = text[: artifact.end(1)] + f"{indent}<version>{version}</version>" + text[artifact.end(1):]
    pom.write_text(text)
    modules = re.search(r"<modules>(.*?)</modules>", text, re.S)
    for module in re.findall(r"<module>([^<]+)</module>", modules.group(1) if modules else ""):
        child = pom.parent / module.strip() / "pom.xml"
        child_text = child.read_text()
        child_parent = re.search(r"<parent>.*?</parent>", child_text, re.S)
        if child_parent:
            fixed = re.sub(r"<version>[^<]*</version>", f"<version>{version}</version>", child_parent.group(0), count=1)
            child.write_text(child_text[: child_parent.start()] + fixed + child_text[child_parent.end():])
        set_version(child, version)


if __name__ == "__main__":
    version = sys.argv[1]
    for directory in sys.argv[2:]:
        set_version(Path(directory) / "pom.xml", version)
        print(f"{directory}/pom.xml -> {version}")
