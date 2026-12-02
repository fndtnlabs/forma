<script setup lang="ts">
import { computed, ref } from "vue";
import RecipeCard from "./RecipeCard.vue";

const props = defineProps<{ recipes: { id: number; title: string; minutes: number }[] }>();
const query = ref("");
const visible = computed(() =>
  props.recipes.filter((recipe) => recipe.title.toLowerCase().includes(query.value.toLowerCase())),
);
const emit = defineEmits<{ select: [id: number] }>();
</script>

<template>
  <section class="recipes" :class="{ empty: visible.length === 0 }">
    <header>
      <h2>{{ visible.length }} recipes</h2>
      <input v-model.trim="query" type="search" placeholder="Search recipes" aria-label="Search" />
    </header>
    <ul v-if="visible.length > 0">
      <li v-for="recipe in visible" :key="recipe.id">
        <RecipeCard :title="recipe.title" :minutes="recipe.minutes" @click="emit('select', recipe.id)">
          <template #badge>
            <span v-if="recipe.minutes < 30" class="badge">Quick</span>
          </template>
        </RecipeCard>
      </li>
    </ul>
    <p v-else>No recipe matches &ldquo;{{ query }}&rdquo;.</p>
    <footer>
      <slot name="footer" :count="visible.length">
        <small>Updated {{ new Date().toLocaleDateString() }}</small>
      </slot>
      <code v-pre>{{ raw }}</code>
    </footer>
  </section>
</template>

<style scoped>
.recipes { display: grid; gap: 1rem; }
.badge { border-radius: 999px; padding: 0 0.5rem; background: var(--accent); }
.recipes.empty > ul { display: none; }
</style>
