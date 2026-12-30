"""Compare release binaries against native Go on the same host and SDK."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import statistics
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]


def parse_samples(text):
    samples = {}
    language = None
    for line in text.splitlines():
        label = re.search(r"(Go|Ghi|go\.exe|ghi\.exe) sample \d+", line)
        if label:
            language = label[1].split(".")[0].lower()
        row = re.search(r"(\d+(?:\.\d+)?) ns/op\s+(\d+) B/op\s+(\d+) allocs/op", line)
        if row and language:
            name = re.search(r"Benchmark(\w+)", line)
            key = name[1] if name else "LanguageFeatures"
            samples.setdefault(key, {}).setdefault(language, []).append(
                [float(row[1]), int(row[2]), int(row[3])])
    if not samples:
        raise ValueError("No benchmark results")
    for name, pair in samples.items():
        if any(len(pair.get(lang, [])) != 5 for lang in ("go", "ghi")):
            raise ValueError(f"Incomplete benchmark: {name}")
    return samples


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("previous", type=Path)
    parser.add_argument("candidate", type=Path)
    parser.add_argument("--previous-features", action="store_true",
                        help="Previous version supports the new feature workload")
    args = parser.parse_args()
    go = shutil.which("go")
    if not go:
        parser.error("Go must be on PATH")
    work = ROOT / ".work"
    work.mkdir(exist_ok=True)
    out = Path(tempfile.mkdtemp(prefix="comparison-", dir=work))
    print(out, flush=True)
    env = dict(os.environ, GHI_GO=go, GHI_PERF="1", GOTOOLCHAIN="local",
               GOMAXPROCS="8", GOWORK="off", GOFLAGS="")
    report = {"sdk": subprocess.check_output([go, "version"], cwd=ROOT, env=env, text=True).strip()}
    for label, path in [("previous", args.previous), ("candidate", args.candidate)]:
        path = path.resolve(strict=True)
        env["GHI_PERF_COMPILER"] = str(path)
        version = subprocess.check_output([path, "-v"], env=env, text=True).strip()
        print(label, version, flush=True)
        tests = "^TestComparison$"
        if label == "candidate" or args.previous_features:
            tests += "|^TestLanguageFeatures$"
        log = out / (label + ".log")
        with log.open("w", encoding="utf8") as stream:
            subprocess.run([go, "test", "./tests/performance", "-run", tests, "-v", "-count=1"],
                           cwd=ROOT, env=env, stdout=stream, stderr=subprocess.STDOUT, check=True)
        report[label] = {"version": version, "sha256": hashlib.sha256(path.read_bytes()).hexdigest(),
                         "samples": parse_samples(log.read_text(encoding="utf8"))}
    (out / "samples.json").write_text(json.dumps(report, indent=2), encoding="utf8")
    previous = report["previous"]["samples"]
    candidate = report["candidate"]["samples"]
    if set(previous) ^ set(candidate) != (set() if args.previous_features else {"LanguageFeatures"}) or "LanguageFeatures" not in candidate:
        raise ValueError("Mismatched benchmark sets")
    print("Workload                 Go ns    Ghi ns  Ghi/Go Ghi/prev  allocs Go/prev/Ghi")
    for name, pair in candidate.items():
        def median(points, column=0):
            return statistics.median(row[column] for row in points)
        native, current = median(pair["go"]), median(pair["ghi"])
        old = previous.get(name, {}).get("ghi")
        ratio = f"{current / median(old):.2f}" if old else "n/a"
        allocs = [median(pair["go"], 2), median(old, 2) if old else "-", median(pair["ghi"], 2)]
        print(f"{name:22} {native:7.2f} {current:9.2f} {current/native:7.2f} {ratio:8}  " +
              "/".join(map(str, allocs)))


if __name__ == "__main__":
    main()
