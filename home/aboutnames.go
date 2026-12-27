package home

// The names that About knows: manifests, languages by the end of a file's
// name, and packages. A package that is not here is no tag: a page has room
// for the few that a person would look for.

var isManifest = map[string]bool{"package.json": true, "go.mod": true, "pyproject.toml": true, "requirements.txt": true, "environment.yml": true, "Pipfile": true, "Cargo.toml": true, "composer.json": true, "Gemfile": true,
	"pom.xml": true, "build.gradle": true, "build.gradle.kts": true, "Dockerfile": true, "compose.yaml": true, "compose.yml": true, "docker-compose.yaml": true, "docker-compose.yml": true,
	"Chart.yaml": true, "kustomization.yaml": true, "main.tf": true, "ansible.cfg": true, "alembic.ini": true, "dbt_project.yml": true, "mkdocs.yml": true, "index.html": true}

var languageOf = map[string]string{
	".go": "Go", ".py": "Python", ".ts": "TypeScript", ".tsx": "TypeScript", ".mts": "TypeScript", ".js": "JavaScript", ".jsx": "JavaScript", ".mjs": "JavaScript", ".cjs": "JavaScript",
	".vue": "Vue", ".svelte": "Svelte", ".astro": "Astro", ".rs": "Rust", ".java": "Java", ".kt": "Kotlin", ".kts": "Kotlin", ".scala": "Scala", ".rb": "Ruby", ".php": "PHP",
	".c": "C", ".h": "C", ".cpp": "C++", ".cc": "C++", ".hpp": "C++", ".cs": "C#", ".swift": "Swift", ".m": "MATLAB", ".r": "R", ".rmd": "R", ".jl": "Julia", ".f90": "Fortran", ".f": "Fortran",
	".sh": "Shell", ".bash": "Shell", ".fish": "Shell", ".lua": "Lua", ".ex": "Elixir", ".exs": "Elixir", ".erl": "Erlang", ".hs": "Haskell", ".ml": "OCaml", ".zig": "Zig", ".nim": "Nim", ".dart": "Dart",
	".sql": "SQL", ".tf": "HCL", ".hcl": "HCL", ".nix": "Nix", ".tex": "TeX", ".ipynb": "Jupyter", ".css": "CSS", ".scss": "CSS", ".md": "Markdown", ".mdx": "Markdown", ".rst": "Markdown",
}

// tagOf names a package, in lower case. An image of Docker Compose is after
// "image ".
var tagOf = map[string]string{
	"vue": "Vue", "nuxt": "Nuxt", "quasar": "Quasar", "vuetify": "Vuetify", "react": "React", "next": "Next.js", "svelte": "Svelte", "@angular/core": "Angular", "astro": "Astro", "vite": "Vite", "tailwindcss": "Tailwind",
	"express": "Express", "fastify": "Fastify", "@nestjs/core": "NestJS", "electron": "Electron", "@tauri-apps/api": "Tauri", "tauri": "Tauri", "storybook": "Storybook", "@docusaurus/core": "Docusaurus", "vitepress": "VitePress",
	"three": "Three.js", "d3": "D3", "echarts": "ECharts", "chart.js": "Chart.js", "prisma": "Prisma", "@prisma/client": "Prisma", "drizzle-orm": "Drizzle",
	"maplibre-gl": "MapLibre", "leaflet": "Leaflet", "ol": "OpenLayers", "mapbox-gl": "Mapbox", "cesium": "Cesium", "deck.gl": "deck.gl", "@deck.gl/core": "deck.gl", "folium": "Folium", "geopandas": "GeoPandas",
	"survey-core": "SurveyJS", "survey-library": "SurveyJS", "@formkit/vue": "FormKit", "formiojs": "Form.io", "@formio/js": "Form.io", "image limesurvey": "LimeSurvey",
	"django": "Django", "flask": "Flask", "fastapi": "FastAPI", "streamlit": "Streamlit", "dash": "Dash", "shiny": "Shiny", "sqlalchemy": "SQLAlchemy", "alembic": "Alembic", "celery": "Celery",
	"pandas": "Pandas", "polars": "Polars", "numpy": "NumPy", "torch": "PyTorch", "tensorflow": "TensorFlow", "scikit-learn": "scikit-learn", "jupyter": "Jupyter", "jupyterlab": "Jupyter",
	"apache-airflow": "Airflow", "dagster": "Dagster", "prefect": "Prefect", "luigi": "Luigi", "dbt-core": "dbt", "snakemake": "Snakemake", "click": "Click", "typer": "Typer",
	"psycopg": "PostgreSQL", "psycopg2": "PostgreSQL", "psycopg2-binary": "PostgreSQL", "asyncpg": "PostgreSQL", "pg": "PostgreSQL", "github.com/jackc/pgx/v5": "PostgreSQL", "github.com/lib/pq": "PostgreSQL",
	"image postgres": "PostgreSQL", "image postgis": "PostGIS", "image timescaledb": "TimescaleDB", "image timescaledb-ha": "TimescaleDB", "image mysql": "MySQL", "image mariadb": "MariaDB", "image mongo": "MongoDB",
	"image redis": "Redis", "image valkey": "Valkey", "image nginx": "nginx", "image traefik": "Traefik", "image caddy": "Caddy", "image geoserver": "GeoServer", "image keycloak": "Keycloak", "image grafana": "Grafana", "image prometheus": "Prometheus", "image minio": "MinIO", "image elasticsearch": "Elasticsearch", "image rabbitmq": "RabbitMQ",
	"redis": "Redis", "mongoose": "MongoDB", "better-sqlite3": "SQLite", "modernc.org/sqlite": "SQLite", "github.com/mattn/go-sqlite3": "SQLite", "github.com/duckdb/duckdb-go/v2": "DuckDB", "duckdb": "DuckDB",
	"github.com/spf13/cobra": "Cobra", "github.com/urfave/cli/v2": "urfave/cli", "github.com/urfave/cli/v3": "urfave/cli", "github.com/charmbracelet/bubbletea": "Bubble Tea", "charm.land/bubbletea/v2": "Bubble Tea", "github.com/gin-gonic/gin": "Gin",
	"clap": "Clap", "tokio": "Tokio", "axum": "Axum", "actix-web": "Actix", "wasm-bindgen": "WebAssembly", "ifcopenshell": "IfcOpenShell", "web-ifc": "web-ifc",
}

// topicOf names a topic of a forge that is no package's name.
var topicOf = map[string]string{"postgresql": "PostgreSQL", "postgres": "PostgreSQL", "postgis": "PostGIS", "docker": "Docker", "docker-compose": "Docker Compose", "maplibre": "MapLibre", "vuejs": "Vue", "vue3": "Vue",
	"nextjs": "Next.js", "reactjs": "React", "terraform": "Terraform", "ansible": "Ansible", "helm": "Helm", "airflow": "Airflow", "openlayers": "OpenLayers", "mkdocs": "MkDocs"}
