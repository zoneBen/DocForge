<script setup lang="ts">
const props = defineProps<{ name: string; size?: number }>();

const paths: Record<string, string[]> = {
  dashboard: ['M4 4h7v7H4z', 'M13 4h7v4h-7z', 'M13 10h7v10h-7z', 'M4 13h7v7H4z'],
  documents: ['M7 3h8l4 4v14H7z', 'M15 3v4h4', 'M10 12h6', 'M10 16h6'],
  plus: ['M12 5v14', 'M5 12h14'],
  customers: ['M9 11a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7z', 'M2.5 20c.7-3.4 3.3-5.5 6.5-5.5s5.8 2.1 6.5 5.5', 'M16 8.5a2.5 2.5 0 1 0 0-5', 'M17.5 14.5c2 .6 3.4 2.5 4 5.5'],
  products: ['M3 7l9-4 9 4-9 4z', 'M3 7v10l9 4 9-4V7', 'M12 11v10'],
  memory: ['M4 5h11l5 7-5 7H4z', 'M9 9.5a1.5 1.5 0 1 0 0 3 1.5 1.5 0 0 0 0-3z', 'M9 9.5v4', 'M11.5 10h2.5'],
  'doc-types': ['M4 5h16', 'M4 12h16', 'M4 19h10', 'M17 17l2 2 3-4'],
  clauses: ['M5 4h11a3 3 0 0 1 3 3v13H8a3 3 0 0 1-3-3z', 'M8 8h8', 'M8 12h8', 'M8 16h5'],
  bindings: ['M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1', 'M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1'],
  templates: ['M4 4h16v16H4z', 'M4 9h16', 'M9 9v11'],
  company: ['M4 21V7l8-4 8 4v14', 'M9 21v-5h6v5', 'M8 10h2', 'M14 10h2', 'M8 13h2', 'M14 13h2'],
  users: ['M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8z', 'M4 21c1-4 4-6 8-6s7 2 8 6'],
  print: ['M6 9V3h12v6', 'M6 18H4a2 2 0 0 1-2-2v-5a2 2 0 0 1 2-2h16a2 2 0 0 1 2 2v5a2 2 0 0 1-2 2h-2', 'M6 14h12v7H6z'],
  audit: ['M12 3l8 3v6c0 4.5-3.2 7.8-8 9-4.8-1.2-8-4.5-8-9V6z', 'M8.5 12l2.5 2.5 4.5-5'],
  backup: ['M3 7l9-4 9 4-9 4z', 'M3 7v10l9 4 9-4V7', 'M12 11v10', 'M7.5 5l9 4'],
  logout: ['M10 4H5v16h5', 'M14 8l4 4-4 4', 'M18 12H9'],
  password: ['M7 11V8a5 5 0 0 1 10 0v3', 'M5 11h14v10H5z', 'M12 15v3'],
};
</script>

<template>
  <svg
    :width="props.size ?? 18"
    :height="props.size ?? 18"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="1.8"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <path v-for="(d, i) in paths[props.name] || paths.documents" :key="i" :d="d" />
  </svg>
</template>
