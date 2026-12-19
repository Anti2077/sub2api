<template>
  <button type="button" class="theme" :aria-label="themeLabel" :title="themeLabel" @click="toggleTheme">
    <Icon :name="isDark ? 'sun' : 'moon'" size="md" />
  </button>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

const { t } = useI18n()
const isDark = ref(document.documentElement.classList.contains('dark'))
const themeLabel = computed(() => t(isDark.value ? 'home.switchToLight' : 'home.switchToDark'))

function toggleTheme() {
  isDark.value = document.documentElement.classList.toggle('dark')
  localStorage.setItem('theme', isDark.value ? 'dark' : 'light')
}

onMounted(() => {
  const saved = localStorage.getItem('theme')
  if (saved === 'dark' || (!saved && window.matchMedia('(prefers-color-scheme: dark)').matches)) {
    document.documentElement.classList.add('dark')
    isDark.value = true
  }
})
</script>

<style scoped>
.theme { display: inline-grid; place-items: center; width: 44px; height: 44px; flex: none; border-radius: var(--control-radius); color: var(--muted); }
.theme:hover, .theme:focus-visible { color: var(--link); background: var(--well); }
</style>
