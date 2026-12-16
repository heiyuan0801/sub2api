<template>
  <div v-if="cfg && active">
    <RouterLink v-if="cfg.ops?.banner && home" class="ribbon" :to="link">
      <Gift :size="16"/><strong>{{ cfg.ops.banner_text || cfg.title }}</strong>
      <span>{{ timer }}</span><ChevronRight :size="15"/>
    </RouterLink>
    <dialog ref="dialog" :aria-label="cfg.title" @close="dismiss">
      <button aria-label="关闭" @click="dismiss"><X :size="18"/></button>
      <img :src="parcel" alt=""/>
      <h2>{{ cfg.title }}</h2><p>{{ cfg.ops?.popup_text || cfg.subtitle }}</p>
      <b>{{ timer }}</b>
      <RouterLink :to="link" @click="dismiss">查看活动 <ChevronRight :size="16"/></RouterLink>
    </dialog>
  </div>
</template>
<script setup lang="ts">
import { computed, ref, watch, onMounted, onUnmounted, nextTick } from 'vue'
import { useRoute } from 'vue-router'
import { Gift, ChevronRight, X } from '@lucide/vue'
import { useAuthStore } from '@/stores/auth'
import { getFestival, type FestivalConfig } from '@/api/festival'
import parcel from '@/assets/festival/parcel.svg'
const auth=useAuthStore()
const route=useRoute()
const home=computed(()=>route.path!=='/dashboard')
const cfg=ref<FestivalConfig>()
const link=computed(()=>'/festival?key='+cfg.value?.key)
const now=ref(Date.now())
const active=computed(()=>cfg.value && !cfg.value.paused && Date.parse(cfg.value.ends_at)>now.value)
const dialog=ref<HTMLDialogElement>()
const storageKey=computed(()=> 'festival-prompt-'+auth.user?.id+'-'+cfg.value?.key)
const timer=computed(()=>{
  if(!cfg.value)return ''
  const before=Date.parse(cfg.value.starts_at)>now.value
  const seconds=Math.max(0,Math.ceil((Date.parse(before?cfg.value.starts_at:cfg.value.ends_at)-now.value)/1000))
  const clock=[Math.floor(seconds/3600)%24,Math.floor(seconds/60)%60,seconds%60].map(i=>String(i).padStart(2,'0')).join(':')
  return (before?'距开始 ':'距结束 ')+Math.floor(seconds/86400)+' 天 '+clock
})
function dismiss(){
  dialog.value?.close()
  localStorage.setItem(storageKey.value,'1')
}
watch([active,storageKey,home],async()=>{
  if(!active.value || !cfg.value?.ops?.popup || !auth.user?.id || home.value || localStorage.getItem(storageKey.value))return
  await nextTick()
  dialog.value?.showModal()
  if(dialog.value?.open)localStorage.setItem(storageKey.value,'1')
})
let tick:number
let offset=0
async function refresh(){
  const data=await getFestival().catch(()=>null)
  cfg.value=data?.config
  if(data){offset=Date.parse(data.now)-Date.now();now.value=Date.now()+offset}
}
onMounted(()=>{
  void refresh()
  let seconds=0
  tick=window.setInterval(()=>{
    now.value=Date.now()+offset
    if(++seconds%60===0&&!document.hidden)void refresh()
  },1000)
})
onUnmounted(()=>clearInterval(tick))
</script>
<style scoped>
.ribbon,dialog a{display:flex;align-items:center;justify-content:center;gap:10px;background:linear-gradient(110deg,#073c31,#156148);color:#fff5d7;padding:9px 18px;font-size:14px;position:relative;z-index:2;flex-wrap:wrap}.ribbon span{font-size:12px;font-variant-numeric:tabular-nums}dialog{margin:auto;max-width:min(390px,92vw);background:#fffbef;color:#123f33;text-align:center;border-radius:24px;padding:30px}dialog::backdrop{background:#0c211c88}dialog img{height:120px;margin:auto}dialog button{position:absolute;right:18px;top:18px}dialog h2{font-size:25px;font-weight:700;margin:12px 0}dialog b{display:block;margin:12px;color:#aa3926}dialog a{border-radius:22px}
</style>
