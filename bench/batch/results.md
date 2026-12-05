# Batch results

Written by `report.py` from the runs of `bench.sh`, 2026-12-05, on this checkout (go-fast-ooxml v0.13.3, go-fast-core v0.4.6). The method is in [`README.md`](README.md).

- **Wall** is the fastest of the repetitions, and **CPU** that run's user and system time. **Peak memory** is the median of the repetitions' peaks.
- **Failed** counts the files that raised an error or panicked.
- **Text** is the characters each tool gave. The tools write different things: the tab of an empty cell, a merged cell's text once or for each cell it covers.
- **Slowest file** is the longest single call.

### All 1,980 files, mixed

| Tool | Workers | Wall | CPU | Peak memory | Files | Failed | Text (M chars) | Slowest file |
|---|---|---|---|---|---|---|---|---|
| this library, GOGC=400 | 1 | 3.23 s | 3.39 s | 123 MB | 1980 | 1 | 101.9 | 0.12 s |
| this library, GOGC=200 | 1 | 3.34 s | 3.63 s | 85 MB | 1980 | 1 | 101.9 | 0.12 s |
| **this library** | 1 | 3.54 s | 4.15 s | 66 MB | 1980 | 1 | 101.9 | 0.12 s |
| kreuzberg | 1 | 10.14 s | 10.12 s | 4,051 MB | 1980 | 1 | 306.7 | 1.70 s |
| markitdown | 1 | 767.38 s | 766.40 s | 7,026 MB | 1980 | 6 | 125.6 | 60.00 s |
| this library, GOGC=400 | 24 | 0.37 s | 5.90 s | 845 MB | 1980 | 1 | 101.9 | 0.16 s |
| this library, GOGC=200 | 24 | 0.40 s | 6.28 s | 547 MB | 1980 | 1 | 101.9 | 0.16 s |
| **this library** | 24 | 0.46 s | 6.91 s | 341 MB | 1980 | 1 | 101.9 | 0.18 s |
| kreuzberg | 24 | 3.50 s | 21.06 s | 11,408 MB | 1980 | 1 | 306.7 | 3.08 s |
| markitdown | 24 | 112.70 s | 1090.68 s | 26,600 MB | 1980 | 6 | 125.6 | 60.00 s |

### Word: 1,411 files

| Tool | Workers | Wall | CPU | Peak memory | Files | Failed | Text (M chars) | Slowest file |
|---|---|---|---|---|---|---|---|---|
| **this library** | 1 | 1.54 s | 1.79 s | 30 MB | 1411 | 0 | 22.8 | 0.06 s |
| kreuzberg | 1 | 1.66 s | 1.66 s | 111 MB | 1411 | 0 | 25.1 | 0.17 s |
| docx-rs | 1 | 4.02 s | 4.01 s | 228 MB | 1411 | 4 | 22.5 | 0.32 s |
| docx2txt | 1 | 12.54 s | 12.49 s | 394 MB | 1411 | 0 | 23.1 | 1.43 s |
| python-docx | 1 | 15.93 s | 15.91 s | 1,097 MB | 1411 | 2 | 24.4 | 1.03 s |
| **this library** | 24 | 0.26 s | 2.93 s | 140 MB | 1411 | 0 | 22.8 | 0.15 s |
| kreuzberg | 24 | 0.34 s | 3.02 s | 428 MB | 1411 | 0 | 25.1 | 0.23 s |
| docx-rs | 24 | 0.77 s | 6.71 s | 979 MB | 1411 | 4 | 22.5 | 0.50 s |
| python-docx | 24 | 2.16 s | 25.50 s | 3,850 MB | 1411 | 2 | 24.4 | 1.36 s |
| docx2txt | 24 | 2.76 s | 19.95 s | 1,363 MB | 1411 | 0 | 23.1 | 1.75 s |

### Excel: 499 files

| Tool | Workers | Wall | CPU | Peak memory | Files | Failed | Text (M chars) | Slowest file |
|---|---|---|---|---|---|---|---|---|
| **this library** | 1 | 1.84 s | 2.15 s | 72 MB | 499 | 1 | 78.6 | 0.12 s |
| calamine | 1 | 4.26 s | 4.25 s | 1,622 MB | 499 | 1 | 280.3 | 0.61 s |
| kreuzberg | 1 | 8.58 s | 8.55 s | 4,075 MB | 499 | 1 | 281.2 | 1.60 s |
| openpyxl | 1 | 30.29 s | 30.20 s | 315 MB | 499 | 3 | 327.7 | 2.41 s |
| **this library** | 24 | 0.27 s | 3.57 s | 360 MB | 499 | 1 | 78.6 | 0.17 s |
| calamine | 24 | 1.25 s | 7.21 s | 6,646 MB | 499 | 1 | 280.3 | 1.16 s |
| kreuzberg | 24 | 3.47 s | 18.17 s | 11,399 MB | 499 | 1 | 281.2 | 3.15 s |
| openpyxl | 24 | 3.94 s | 46.07 s | 2,385 MB | 499 | 3 | 327.7 | 3.00 s |

### PowerPoint: 70 files

| Tool | Workers | Wall | CPU | Peak memory | Files | Failed | Text (M chars) | Slowest file |
|---|---|---|---|---|---|---|---|---|
| kreuzberg | 1 | 0.10 s | 0.10 s | 24 MB | 70 | 0 | 0.4 | 0.02 s |
| **this library** | 1 | 0.11 s | 0.12 s | 55 MB | 70 | 0 | 0.4 | 0.01 s |
| pptx-to-md | 1 | 0.17 s | 0.17 s | 13 MB | 70 | 0 | 0.5 | 0.02 s |
| python-pptx | 1 | 0.66 s | 0.65 s | 228 MB | 70 | 0 | 0.4 | 0.05 s |
| **this library** | 24 | 0.03 s | 0.25 s | 186 MB | 70 | 0 | 0.4 | 0.01 s |
| pptx-to-md | 24 | 0.04 s | 0.29 s | 75 MB | 70 | 0 | 0.5 | 0.02 s |
| kreuzberg | 24 | 0.04 s | 0.27 s | 128 MB | 70 | 0 | 0.4 | 0.02 s |
| python-pptx | 24 | 0.21 s | 2.95 s | 1,594 MB | 70 | 0 | 0.4 | 0.07 s |
