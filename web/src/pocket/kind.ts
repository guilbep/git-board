// What a repository is for, guessed from what its forge says of it: its
// topics, then its name, then its language. The kinds are those of git board
// home, which reads the code (home/about.go, kind).
import type { About } from './types.ts';

export const kinds = { map: 'Maps', form: 'Forms', web: 'Web apps', database: 'Databases', data: 'Data flows', cli: 'Commands', library: 'Libraries', infra: 'Servers', docs: 'Documents' } as const;
export type Kind = keyof typeof kinds;

const WORDS: [Kind, string][] = [ // what it is for before how it is built
  ['map', 'map maps maplibre leaflet openlayers mapbox cesium geoserver folium gis webgis geospatial cartography'],
  ['cli', 'cli command-line command-line-tool terminal tui'],
  ['form', 'form forms survey surveys surveyjs limesurvey questionnaire'],
  ['data', 'data airflow dagster dbt snakemake nextflow etl pipeline pipelines dataset datasets data-science notebook notebooks'],
  ['docs', 'docs doc documentation handbook website-content docusaurus mkdocs'],
  ['database', 'database db postgres postgresql postgis sqlite mysql'],
  ['infra', 'terraform ansible helm kubernetes k8s infrastructure infra gitops devops deploy server config'],
  ['library', 'library lib sdk package npm-package framework plugin'],
  ['web', 'web webapp web-app app frontend website site vue vuejs react nuxt nextjs svelte angular django flask fastapi'],
];
const LANGUAGES: Partial<Record<string, Kind>> = {
  Vue: 'web', TypeScript: 'web', JavaScript: 'web', HTML: 'web', Svelte: 'web', CSS: 'web', SCSS: 'web', PHP: 'web', 'Jupyter Notebook': 'data', R: 'data',
  HCL: 'infra', Dockerfile: 'infra', PLpgSQL: 'database', SQL: 'database', TSQL: 'database', TeX: 'docs', Markdown: 'docs',
};
export function kindOf(name: string, a: About = {}): Kind | '' {
  const at = (said: string[]) => WORDS.find(([, words]) => words.split(' ').some((w) => said.includes(w)))?.[0];
  return at((a.topics ?? []).map((t) => t.toLowerCase())) ?? at(name.toLowerCase().split(/[^a-z0-9]+/)) ?? LANGUAGES[a.language ?? ''] ?? '';
}

// Its own picture: where to look, and which file it is. The names are home's
// (home/about.go, icon)
const FILES = ['favicon.svg', 'icon.svg', 'logo.svg', 'favicon.png', 'icon.png', 'logo.png', 'apple-touch-icon.png', 'favicon-96x96.png', 'favicon-32x32.png', 'favicon.ico'];
export const pictureIn = (names: string[]): string | undefined => FILES.find((f) => names.includes(f));
const FOLDERS = ['public', 'static', 'web', 'frontend', 'app', 'client', 'docs', 'assets'];
export const foldersIn = (names: string[]): string[] => FOLDERS.filter((f) => names.includes(f));
const TYPES: Record<string, string> = { svg: 'image/svg+xml', png: 'image/png', ico: 'image/x-icon' };
export const typeOf = (file: string) => TYPES[file.split('.').at(-1)!]!;
