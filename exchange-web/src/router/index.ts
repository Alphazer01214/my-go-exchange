import { createRouter, createWebHistory } from 'vue-router'
export default createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    { path: '/', component: () => import('../MarketPage.vue') },
    { path: '/assets/:view(funding|spot|contract|simulation|history)?', component: () => import('../Assets.vue') },
    {path:'/assets/:action(open|deposit|withdraw|transfer)',redirect:to=>({path:'/assets',query:{action:to.params.action}})},
    { path: '/community', component: () => import('../Community.vue') },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
})
