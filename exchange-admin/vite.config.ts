import {fileURLToPath,URL} from 'node:url'
import {defineConfig} from 'vite'
import vue from '@vitejs/plugin-vue'
export default defineConfig({
 plugins:[vue()],
 build:{outDir:fileURLToPath(new URL('../dist/admin-web',import.meta.url)),emptyOutDir:true},
 server:{host:'127.0.0.1',port:4174,strictPort:true,proxy:{'/api/v1/admin':'http://127.0.0.1:6009'}},
 preview:{host:'127.0.0.1',port:4174,strictPort:true}
})
