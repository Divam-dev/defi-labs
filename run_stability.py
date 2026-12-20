"""Практичне завдання до теми 3: стабільність і формат відповідей LLM.

Запуск:
    pip install openai jsonschema
    python run_stability.py

Налаштування через змінні середовища:
    LLM_BASE_URL  адреса API, сумісного з OpenAI
                  (локальна модель Ollama: http://localhost:11434/v1)
    LLM_API_KEY   ключ API (для Ollama будь-який рядок, наприклад ollama)
    LLM_MODEL     назва моделі, наприклад llama3.1:8b для Ollama
    RUNS          кількість прогонів на запис (за замовчуванням 5)

Вхідні файли поруч зі скриптом: issues.csv (id, text, manual_label),
prompt.txt (шаблон з місцем {text}), schema.json (JSON-схема відповіді).
Результати: runs.jsonl (сирі відповіді) і results.csv (показники).
Перезапуск продовжує роботу: уже виконані запити пропускаються.
"""
import csv
import json
import os
import time
from collections import Counter
from pathlib import Path

import jsonschema
from openai import OpenAI

HERE = Path(__file__).parent
RUNS = int(os.environ.get("RUNS", "5"))
MAX_TOKENS = 300
# None означає: параметр temperature не передається, діє значення постачальника
TEMPERATURES = [0.0, None]


def load_inputs():
    with open(HERE / "issues.csv", encoding="utf-8") as f:
        issues = list(csv.DictReader(f))
    prompt = (HERE / "prompt.txt").read_text(encoding="utf-8")
    schema = json.loads((HERE / "schema.json").read_text(encoding="utf-8"))
    return issues, prompt, schema


def temp_name(t):
    return "default" if t is None else str(t)


def collect(client, model, issues, prompt):
    out_path = HERE / "runs.jsonl"
    done = set()
    if out_path.exists():
        for line in out_path.read_text(encoding="utf-8").splitlines():
            r = json.loads(line)
            done.add((r["id"], r["temperature"], r["run"]))
    with open(out_path, "a", encoding="utf-8") as out:
        for t in TEMPERATURES:
            for run in range(1, RUNS + 1):
                for issue in issues:
                    key = (issue["id"], temp_name(t), run)
                    if key in done:
                        continue
                    params = {"model": model, "max_tokens": MAX_TOKENS,
                              "messages": [{"role": "user",
                                            "content": prompt.replace("{text}", issue["text"])}]}
                    if t is not None:
                        params["temperature"] = t
                    for attempt in range(3):
                        try:
                            resp = client.chat.completions.create(**params)
                            break
                        except Exception as e:  # ліміти швидкості, мережеві збої
                            if attempt == 2:
                                raise
                            print("повтор після помилки:", e)
                            time.sleep(5 * (attempt + 1))
                    usage = resp.usage
                    out.write(json.dumps({
                        "id": issue["id"], "temperature": temp_name(t), "run": run,
                        "model": resp.model, "raw": resp.choices[0].message.content or "",
                        "tokens_in": getattr(usage, "prompt_tokens", None),
                        "tokens_out": getattr(usage, "completion_tokens", None),
                    }, ensure_ascii=False) + "\n")
                    out.flush()
                    print("готово:", key)


def strip_fences(raw):
    """Прибирає обгортку ```json ... ```, яку деякі моделі додають до відповіді."""
    s = raw.strip()
    if s.startswith("```"):
        s = s.split("\n", 1)[1] if "\n" in s else ""
        s = s.rsplit("```", 1)[0]
    return s.strip()


def analyse(rows, texts, manual, schema):
    by_id, valid, grounded = {}, 0, 0
    for r in rows:
        try:
            out = json.loads(strip_fences(r["raw"]))
            jsonschema.validate(out, schema)
        except (json.JSONDecodeError, jsonschema.ValidationError):
            by_id.setdefault(r["id"], []).append(None)
            continue
        valid += 1
        grounded += out["evidence"].strip() in texts[r["id"]]
        by_id.setdefault(r["id"], []).append(out["label"])
    stable = sum(len(set(v)) == 1 and None not in v for v in by_id.values())

    def majority(v):  # нічия -> None
        (label, n), *rest = Counter(v).most_common()
        return label if not rest or rest[0][1] < n else None

    correct = sum(majority(v) == manual[i] for i, v in by_id.items())
    n = len(by_id)
    return {"S": stable / n, "V": valid / len(rows),
            "E": grounded / max(valid, 1), "A": correct / n,
            "tokens_in": sum(r["tokens_in"] or 0 for r in rows),
            "tokens_out": sum(r["tokens_out"] or 0 for r in rows)}


def report(issues, schema):
    rows = [json.loads(l) for l in (HERE / "runs.jsonl").read_text(encoding="utf-8").splitlines()]
    texts = {i["id"]: i["text"] for i in issues}
    manual = {i["id"]: i["manual_label"] for i in issues}
    results = []
    for t in TEMPERATURES:
        sub = [r for r in rows if r["temperature"] == temp_name(t)]
        m = analyse(sub, texts, manual, schema)
        results.append({"temperature": temp_name(t), **m})
        print(f"температура {temp_name(t)}: S={m['S']:.0%} V={m['V']:.0%} "
              f"E={m['E']:.0%} A={m['A']:.0%} токени {m['tokens_in']}/{m['tokens_out']}")
    with open(HERE / "results.csv", "w", newline="", encoding="utf-8") as f:
        w = csv.DictWriter(f, fieldnames=list(results[0]))
        w.writeheader()
        w.writerows(results)
    print("модель у відповідях:", sorted({r["model"] for r in rows}))


if __name__ == "__main__":
    issues, prompt, schema = load_inputs()
    client = OpenAI(base_url=os.environ.get("LLM_BASE_URL"),
                    api_key=os.environ.get("LLM_API_KEY", "ollama"))
    collect(client, os.environ["LLM_MODEL"], issues, prompt)
    report(issues, schema)
