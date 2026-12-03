const fs=require('fs'), path=require('path'), crypto=require('crypto'), {createRequire}=require('module');
// Test/offline fallback only; scripts/build.ps1 remains the release build.
const root=path.resolve(__dirname,'..');process.chdir(root);const harness=process.argv.includes('--harness');
const req=createRequire(path.join(root,'web/package.json')), ts=req('typescript');
const modules=new Map();
function resolve(name,base){
 if(name.endsWith('.css'))return null;
 if(!name.startsWith('.')) return req.resolve(name);
 const p=path.resolve(path.dirname(base),name);
 for(const candidate of [p,p+'.ts',p+'.tsx',p+'.js',path.join(p,'index.ts'),path.join(p,'index.tsx'),path.join(p,'index.js')])if(fs.existsSync(candidate)&&fs.statSync(candidate).isFile())return candidate;
 throw Error('Cannot resolve '+name+' from '+base);
}
function visit(file){
 if(modules.has(file))return modules.get(file).id;
 const id=modules.size, mod={id,code:'',map:{}};modules.set(file,mod);
 let source=/\.(png|webp|jpg|svg)$/.test(file)?'module.exports='+JSON.stringify('data:image/'+(file.endsWith('.svg')?'svg+xml':path.extname(file).slice(1))+';base64,'+fs.readFileSync(file).toString('base64')):fs.readFileSync(file,'utf8');
 source=source.replaceAll('import.meta.env.VITE_CARD_IMAGE_BASE','undefined');
 if(/\.tsx?$/.test(file))source=ts.transpileModule(source,{fileName:file,compilerOptions:{target:ts.ScriptTarget.ES2022,module:ts.ModuleKind.CommonJS,jsx:ts.JsxEmit.ReactJSX,esModuleInterop:true}}).outputText;
 // Only production branch dependencies of the npm CJS entrypoints are needed.
 if(file.includes('/node_modules/')) source=source.replace(/if\s*\(process\.env\.NODE_ENV === ['"]production['"]\)\s*\{([\s\S]*?)\}\s*else\s*\{([\s\S]*?)\}/g,'$1');
 mod.code=source;
 for(const match of source.matchAll(/\brequire\(["']([^"']+)["']\)/g)){
  const name=match[1];if(Object.hasOwn(mod.map,name))continue;
  const dep=resolve(name,file);mod.map[name]=dep===null?null:visit(dep);
 }
 return id;
}
(async()=>{
 const entry=visit(path.join(root,harness?'web/src/arena-harness.tsx':'web/src/main.tsx'));
 const bundle='(()=>{const process={env:{NODE_ENV:"production"}};const mods={'+[...modules.values()].map(m=>`${m.id}:[function(require,module,exports){\n${m.code}\n},${JSON.stringify(m.map)}]`).join(',\n')+'};const cache={};function load(id){if(id===null)return {};if(cache[id])return cache[id].exports;const m={exports:{}};cache[id]=m;const [fn,map]=mods[id];fn(n=>{if(!(n in map))throw Error("Unknown module "+n);return load(map[n])},m,m.exports);return m.exports}load('+entry+');})();';
 let css;
 const cssArg=process.argv.find(a=>a.startsWith('--css-file='));
 if(cssArg){css=fs.readFileSync(cssArg.slice(11),'utf8');}else{
 const tailwind=req('tailwindcss'), {Scanner}=req('@tailwindcss/oxide');
 const scanner=new Scanner({sources:[{base:path.join(root,'web/src'),pattern:'**/*.{ts,tsx}',negated:false},{base:path.join(root,'packages/duel-interface'),pattern:'**/*.{ts,tsx}',negated:false}]});
 const cssSource=fs.readFileSync('web/src/index.css','utf8').replace(/^@source.*$/gm,'');
 const compiler=await tailwind.compile(cssSource,{base:path.join(root,'web/src'),loadStylesheet:async(id,base)=>{const p=id==='tailwindcss'?path.join(root,'web/node_modules/tailwindcss/index.css'):path.resolve(base,id);return{path:p,base:path.dirname(p),content:fs.readFileSync(p,'utf8')}}});
 css=compiler.build(scanner.scan());
 }
 const hash=s=>crypto.createHash('sha256').update(s).digest('hex').slice(0,12);
 const jsName='arena-'+hash(bundle)+'.js',cssName='arena-'+hash(css)+'.css';
 const out=path.join(root,harness?'validation/arena-harness-dist':'web/dist');fs.rmSync(out,{recursive:true,force:true});fs.mkdirSync(path.join(out,'assets'),{recursive:true});
 fs.writeFileSync(path.join(out,'assets',jsName),bundle);fs.writeFileSync(path.join(out,'assets',cssName),css);
 const html=fs.readFileSync('web/index.html','utf8').replace('<script type="module" src="/src/main.tsx"></script>',`<script defer src="/assets/${jsName}"></script>\n    <link rel="stylesheet" href="/assets/${cssName}">`);
 fs.writeFileSync(path.join(out,'index.html'),html);
 if(!harness)fs.cpSync(path.join(root,'web/public'),out,{recursive:true});console.log('Built',modules.size,'modules',jsName,cssName,bundle.length,css.length);
})().catch(e=>{console.error(e);process.exitCode=1});
