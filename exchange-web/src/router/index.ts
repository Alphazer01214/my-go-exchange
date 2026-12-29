import { createRouter, createWebHistory } from 'vue-router'
export default createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    { path: '/', component: () => import('../MarketPage.vue') },
    { path: '/assets', component: () => import('../Assets.vue') },
    { path: '/community', component: () => import('../Community.vue') },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
})
