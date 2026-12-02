<h1 align="center">IMECA Tool</h1>
<p align="center">
  <strong>Intrusion Modes and Effects Criticality Analysis</strong>
</p>
<p align="center">
  <a href="#installation"><img src="https://img.shields.io/badge/targets-linux%20%7C%20macos%20%7C%20windows%20%7C%20android%20%28termux%29-blue" alt="Target platforms: Linux, macOS, Windows, and Android via Termux"></a>
  <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-1.22+-00ADD8?logo=go&amp;logoColor=white" alt="Go 1.22 or later"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache%202.0-blue" alt="Apache License 2.0"></a>
</p>

## About

IMECA Tool is a cross-platform command-line application for security criticality assessments. It aggregates input scores, maps intrusion modes to effects and countermeasures, and generates criticality matrices and reports.

The tool focuses on cybersecurity assessments but can also support assessments of other adverse events when its scoring model is appropriate.

## Demo and Sample Reports

https://github.com/user-attachments/assets/e3206b04-394a-481a-a513-9b9c52899eb5

The sample reports use a corporate security assessment scenario with intrusion modes, effects, and countermeasures:

- [HTML report](examples/reports/Consolidated_Report_Corporate_Security_Assessment.html)
- [PDF report](examples/reports/Consolidated_Report_Corporate_Security_Assessment.pdf)
- [XLSX report](examples/reports/Consolidated_Report_Corporate_Security_Assessment.xlsx)

Download the HTML report and open it locally to view it as a web page.

## Features

- Assessments with one or more experts, attackers, and targets
- Criticality assessment using weighted averages of intrusion probability and consequence severity
- Configurable scoring scale and criticality matrix size
- Intrusion modes, effects, countermeasures, and their mappings
- Assessments with and without countermeasures
- Occurrence probability and consequence severity assessments, criticality matrices, and consolidated reports
- Export to XLSX, HTML, and PDF
- Local JSON project storage

## Installation

Download a prebuilt executable for your platform if one is available, or build the application from source below.

### Run the Executable

The commands below assume the terminal is in the executable's directory. Use the actual filename if it differs from `imeca-tool` or `imeca-tool.exe`. Run the application from a writable directory; see [Data and Reports](#data-and-reports) for where files are stored.

On Linux, macOS, or Android via Termux, make the file executable if necessary, then run it:

```bash
chmod +x ./imeca-tool
./imeca-tool
```

On Android, use a build compatible with Termux and your device. Keep the executable in Termux's private storage, such as `$HOME`, rather than Android shared storage. On macOS, unsigned downloads may be blocked.

On Windows, double-click the executable or run it from PowerShell:

```powershell
.\imeca-tool.exe
```

### Build from Source

Go 1.22 or later is required.

```bash
git clone https://github.com/roolsec/imeca-tool.git
cd imeca-tool
go build -o imeca-tool ./cmd/imeca-tool
```

On Windows, use this build command instead:

```powershell
go build -o imeca-tool.exe ./cmd/imeca-tool
```

Alternatively, run the application directly from the project directory:

```bash
go run ./cmd/imeca-tool
```

## Usage

1. Create or open a project.
2. Configure experts and their weights, attackers, targets, the scoring scale, and matrix size.

   Changing the maximum scoring scale proportionally rescales existing scores and rounds them to two decimal places.

3. Add intrusion modes and enter intrusion probability scores for each attacker and expert.
4. Add effects and enter consequence severity scores for each target and expert.
5. Link intrusion modes to effects.
6. Add countermeasures, link them to intrusion modes or effects, and enter the corresponding scores with those countermeasures.
7. Review the assessment tables and matrices, then export reports.

A new project starts with one expert, one attacker, one target, a maximum scoring scale of 100, and a 3×3 matrix.

## Methodology and Limitations

IMECA is a method for assessing the criticality of security threats by considering the likelihood of intrusions and the severity of their consequences. The tool calculates weighted averages from the scores provided and places the resulting assessments on a criticality matrix.

- Scores can represent expert judgments or be based on research and measurements. Users enter them on the configured scoring scale; the tool does not verify their sources.
- Results depend on the input data and assumptions; they do not eliminate bias or establish compliance with a standard.
- Scores with countermeasures are entered by users; the tool does not measure control effectiveness.
- The tool assesses each countermeasure separately; it does not calculate their combined effect. Mode-effect pairs without a mapped countermeasure are omitted from the matrix with countermeasures.
- Adding an attacker, target, or expert after entering scores can leave the assessment incomplete. Check the assessment tables and complete the missing scores before interpreting the matrices: an attacker or target with no scores can be treated as zero in matrix calculations. Averages use the available expert scores.

### References

IMECA and its applications are discussed in:

1. R. Podgornyi and V. Kharchenko, *Security Assessment and Choice of Messengers Using the IMECA Method*, Electronic Modeling, vol. 46, no. 3, pp. 73–96, 2024. [doi:10.15407/emodel.46.03.073](https://doi.org/10.15407/emodel.46.03.073)
2. O. Veprytska and V. Kharchenko, *Extended IMECA Technique for Assessing Risks of Successful Cyberattacks*, 13th International Conference on Dependable Systems, Services and Technologies (DESSERT), 2023. [doi:10.1109/DESSERT61349.2023.10416447](https://doi.org/10.1109/DESSERT61349.2023.10416447)
3. H. Zemlianko and V. Kharchenko, *Cybersecurity Risk Analysis of Multifunctional UAV Fleet Systems: a Conceptual Model and IMECA-Based Technique*, Radioelectronic and Computer Systems, no. 4, pp. 152–170, 2023. [doi:10.32620/reks.2023.4.11](https://doi.org/10.32620/reks.2023.4.11)

These references provide methodological background; the tool does not claim to implement every technique described in them.

## Data and Reports

Paths are relative to the directory from which the application is run:

- `data/projects/` contains project data in JSON files.
- `results/<Project>/` contains exported reports.
- Some interface strings are loaded from `lang/en.lang`. Edit the file in a text editor and restart the application to apply changes.

Project data and reports are not encrypted and can contain sensitive assessment information. Access depends on operating system permissions; protect and back up these files appropriately.

## Architecture

The CLI communicates with a controller, which coordinates the project service, analysis engine, and report exporters. Project data is stored through a repository backed by JSON files.

```
cmd/imeca-tool/     Application entry point
pkg/cli/            Terminal interface
pkg/controller/     UI connector and view models
pkg/service/        Project operations
pkg/repository/     Storage abstraction
pkg/db/             JSON data store
pkg/engine/         Assessment calculations
pkg/export/         Report generation
pkg/schema/         Domain types and data transfer objects
pkg/lang/           Language strings
```

## Author and License

**Author:** [roolsec](https://github.com/roolsec)

**Contact:** roolsec [at] cdua [dot] org

**License:** [Apache License 2.0](LICENSE)

## Third-Party Notices

PDF reports use the Liberation Sans font family, licensed under the SIL Open Font License 1.1. See [NOTICE](NOTICE) and the [font documentation](pkg/export/fonts/README.md).
