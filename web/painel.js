// Desenha o painel que aparece em volta do jogo: as teclas do videogame e os botões de
// salvar, voltar, volume e menu. Devolve as imagens e o arquivo de sobreposição do RetroArch.
const PROPORCAO={nds:2,ps1:4/3,nes:4/3,snes:4/3,n64:4/3,gb:10/9,gbc:10/9,gba:3/2,md:4/3,sms:4/3,saturn:4/3,pce:4/3};
// nomes das teclas do RetroArch como aparecem para o usuário
const NOME_TECLA={enter:'Enter',kp_enter:'Enter num.',backspace:'Backspace',space:'Espaço',escape:'Esc',tab:'Tab',shift:'Shift',rshift:'Shift dir.',ctrl:'Ctrl',rctrl:'Ctrl dir.',insert:'Insert',del:'Delete',home:'Home',end:'End',pageup:'Page Up',pagedown:'Page Down',comma:',',period:'.',add:'+ num.',subtract:'− num.',multiply:'* num.',divide:'/ num.',up:'↑',down:'↓',left:'←',right:'→'};
const nomeTecla=t=>NOME_TECLA[t]||(/^num\d$/.test(t)?t[3]:/^keypad\d$/.test(t)?t[6]+' num.':t.toUpperCase());
const SAIR='play_replay',PAUSA='replay_slot_increase',ESCONDE='replay_slot_decrease'; // só avisam o Fliperama (sair.go)
const ALTURA_BARRA=.042; // da tela, na barra do DS
const LUGAR={x:[0,-1],a:[1,0],b:[0,1],y:[-1,0]};
function desenharPainel(s,W,H,comControle,ps5,atalhos,pad,bot){
 const u=H/1080,COR={fundo:'#17131f',cartao:'#241d2d',linha:'#3a3047',texto:'#f6f0e4',suave:'#a99fb5',foco:'#ffc857'},F=(t,p)=>`${p||600} ${Math.round(t*u)}px Bahnschrift,"Segoe UI",Inter,Arial,sans-serif`;
 const imgs={},R=Math.round,c=s.controle,prop=PROPORCAO[s.id],USB=ps5?{start:'Options',select:'Create',l:'L1',r:'R1',l2:'L2',r2:'R2',l3:'L3',r3:'R3',x:'△',a:'○',b:'✕',y:'□'}:{start:'Start',select:'Select',l:'LB',r:'RB',l2:'LT',r2:'RT',l3:'L3',r3:'R3',x:'Y',a:'B',b:'A',y:'X'};
 const rotulo=(t,m)=>m?USB[t.b]:nomeTecla(t.t);
 // folha: um pedaço da tela com desenho e botões clicáveis; as posições são relativas à folha
 function folha(nome,x,y,w,h,pintar,transparente){
  [x,y,w,h]=[x,y,w,h].map(R);const cv=document.createElement('canvas');cv.width=w;cv.height=h;const g=cv.getContext('2d'),zonas=[];
  if(!transparente){g.fillStyle=COR.fundo;g.fillRect(0,0,w,h)}
  const o={g,w,h,
   caixa(x,y,w,h,cor,borda,r=12){const g=o.g;g.beginPath();g.roundRect(x+.5,y+.5,w-1,h-1,r*u);if(cor){g.fillStyle=cor;g.fill()}if(borda){g.strokeStyle=borda;g.lineWidth=Math.max(1,1.6*u);g.stroke()}},
   texto(t,x,y,tam,cor,al='left',peso){const g=o.g;g.font=F(tam,peso);let k=tam;while(o.max&&g.measureText(t).width>o.max&&k>9)g.font=F(--k,peso);g.fillStyle=cor||COR.texto;g.textAlign=al;g.textBaseline='middle';g.fillText(t,x,y+tam*u*.04)},
   larg(t,tam,peso){const g=o.g;g.font=F(tam,peso);return g.measureText(t).width},
   tecla(t,x,y,tam=24,min=40){const l=Math.max(min*u,o.larg(t,tam)+18*u),a=40*u*(tam/24);o.caixa(x-l/2,y-a/2,l,a,COR.cartao,COR.texto,7);o.texto(t,x,y,tam,COR.texto,'center');return l},
   // o botão comum é uma imagem à parte, por cima do desenho do botão apertado; ao clicar, o
   // RetroArch esconde a imagem de cima e o apertado aparece
   botao(b,x,y,w,h,t,sub,prox,forte,luz){[x,y,w,h]=[x,y,w,h].map(R);
    const z={b,x:x+w/2,y:y+h/2,w:w/2,h:h/2,prox},pinta=(o,x,y,ap)=>{const e=ap?3*u:0,cor=ap||forte?'#231a08':COR.texto,sc=ap||forte?'#5a4515':COR.suave;o.caixa(x+e,y+e,w-2*e,h-2*e,ap?(forte?'#fff1cc':COR.foco):forte?COR.foco:COR.cartao,ap||forte?null:COR.linha);o.max=w-12*u;const d=ap?1.5*u:0;
     if(sub&&h<60*u){const a=o.larg(t,16),b=o.larg(sub,13,500),v=8*u,i=x+(w-a-b-v+(luz?20*u:0))/2;if(luz)z.luz=[i-14*u,y+h/2,12*u];o.max=0;o.texto(t,i,y+h/2+d,16,cor);o.texto(sub,i+a+v,y+h/2+d,13,sc,'left',500)}
     else if(h<60*u)o.texto(t,x+w/2,y+h/2+d,16,cor,'center');
     else if(sub){o.texto(t,x+w/2,y+h*.37+d,24,cor,'center');o.texto(sub,x+w/2,y+h*.73+d,18,sc,'center',500)}else o.texto(t,x+w/2,y+h/2+d,24,cor,'center');o.max=0};
    if(transparente)pinta(o,x,y,false);
    else{pinta(o,x,y,true);const l=z.luz,cv=document.createElement('canvas'),fora=o.g;cv.width=w;cv.height=h;o.g=cv.getContext('2d');o.g.fillStyle=COR.fundo;o.g.fillRect(0,0,w,h);pinta(o,0,0,false);o.g=fora;z.luz=l;z.img=nome+'b'+zonas.length+'.png';imgs[z.img]=cv.toDataURL('image/png')}
    zonas.push(z)}};
  pintar(o);imgs[nome+'.png']=cv.toDataURL('image/png');return{img:nome+'.png',x,y,w,h,zonas}}
 const acha=b=>c.teclas.find(t=>t.b===b);
 const cruz=(o,cx,cy,d,m)=>(m?['up','down','left','right']:c.dir).map(nomeTecla).forEach((t,i)=>o.tecla(t,cx+[0,0,-d,d][i],cy+[-d,d,0,0][i],24,40));
 // botões da mão direita, na mesma posição do controle original
 function losango(o,cx,cy,d,m){for(const b in LUGAR){const t=acha(b);if(!t)continue;const x=cx+LUGAR[b][0]*d,y=cy+LUGAR[b][1]*d,r=29*u,rt=rotulo(t,m);
   o.g.beginPath();o.g.arc(x,y,r,0,7);o.g.fillStyle=COR.foco;o.g.fill();o.texto(t.n,x,y,t.n.length>1?18:28,'#231a08','center',700);
   if(rt!==t.n){const L=LUGAR[b];ds=s.id==='nds',aoLado=ds||L[1]<0;o.tecla(rt,x+(aoLado?(ds&&L[0]<0?-48:48)*u:0),y+(aoLado?0:46*u),19,30)}}}
 const letras=k=>[0,2,1,3].map(i=>nomeTecla(k[i])).join(' '); // na ordem em que ficam no teclado
 const lista=m=>{const l=[];for(const b of['l','r','l2','r2','start','select','l3','r3']){const t=acha(b);if(t&&!(s.id==='nds'&&b==='r3'))l.push([t.n,rotulo(t,m)])}
  if(c.esq?.length){l.push(['Analógico',m?'Esquerdo':letras(c.esq)]);l.push(['Analógico 2',m?'Direito':letras(c.dire)])}
  if(['nds','3ds','wiiu'].includes(s.id))l.push(['Tela de toque','Mouse']);return l};
 const linhas=(o,l,x,y,w,a)=>l.forEach(([n,t],i)=>{const cy=y+i*a+a/2,k=o.larg(t,20)+18*u;o.max=w-k-14*u;o.texto(n,x,cy,21,COR.suave,'left',500);o.max=0;o.tecla(t,x+w-Math.max(34*u,k)/2,cy,20,34)});
 const facil=c.teclas.filter(t=>LUGAR[t.b]).every(t=>rotulo(t,0)===t.n);
 const titulo=m=>m?'Botões do controle':'Teclas do teclado',NOPAD=pad==='ps'?{save_state:'Create + R1',screenshot:'Create + L1',exit_emulator:'Create+Options',menu_toggle:'L3 + R3'}:{menu_toggle:'L3 + R3'},atalho=(m,b)=>m?NOPAD[b]||'':nomeTecla(atalhos[b]);
 // lugar do jogo: o maior possível, deixando uma coluna de cada lado para os controles
 const coluna=R(200*u),vp=(()=>{if(!prop)return null;if(s.id==='nds'){const topo=R(H*ALTURA_BARRA),h=Math.min(W/2,H-topo),w=h*2;return[R((W-w)/2),R(Math.max(topo,Math.min(H-h,(H+topo-h)/2))),R(w),R(h)]}
  const w=Math.min(W-2*coluna,H*prop),h=w/prop;return[R((W-w)/2),R((H-h)/2),R(w),R(h)]})();
 const modo=s.id==='nds'?'ds':vp?'lados':'sobre',lado=modo==='sobre'?R(240*u):vp[0];
 // a barra do DS é baixa, para sobrar tela; o espaço acima da tela de baixo é do mapa (mapa.go)
 const barra=(m,alt)=>{const tipo=m?'c':'t';return folha('barra'+tipo,0,0,W,alt,o=>{const a=alt-10*u,y=5*u,f=.88*W/(1920*u);let x=10*u;const b=(w,...r)=>{o.botao(r[0],x,y,w*f*u,a,...r.slice(1));x+=(w+7)*f*u},vao=()=>x+=18*f*u,L=m?70:0;
   b(130+L,'save_state','Salvar',atalho(m,'save_state'),0,1);b(170+L,'screenshot','Meus saves',atalho(m,'screenshot'));vao();
   b(105,'volume_down','Vol −',atalho(m,'volume_down'));b(105,'volume_up','Vol +',atalho(m,'volume_up'));b(105,'audio_mute','Mudo',atalho(m,'audio_mute'));vao();
   b(160,'toggle_fast_forward','Acelerar',atalho(m,'toggle_fast_forward'));b(115,PAUSA,'Pausar',atalho(m,PAUSA));b(105+L/2,'menu_toggle','Menu',atalho(m,'menu_toggle'));b(160,'r3','Trocar telas',rotulo(acha('r3'),m));if(bot){vao();b(115,'retrok_f14','Bot','F7',0,0,1)}vao();b(90,'overlay_next','Ocultar','','o');
   const s=(m?200:100)*f*u;o.botao(SAIR,W-10*u-s,y,s,a,'Sair',atalho(m,'exit_emulator'))})};
 const paginas={};
 for(const m of[0,1]){const tipo=m?'c':'t';
  if(modo==='ds'){paginas[tipo]=[barra(m,R(H*ALTURA_BARRA))];
  }else paginas[tipo]=[folha('esq'+tipo,0,0,lado,H,o=>{const x=14*u,w=o.w-28*u,k=o.w/2,e=Math.min(1,o.w/(236*u));o.max=w;o.texto(titulo(m),k,36*u,22,COR.suave,'center',500);o.max=0;
    cruz(o,k,150*u,54*u,m);losango(o,k,340*u,64*u*e,m);linhas(o,lista(m).map(([n,t])=>[n,t==='Backspace'&&o.w<230*u?'Backsp.':t]),x,488*u,w,54*u)}),
   folha('dir'+tipo,W-lado,0,lado,H,o=>{const x=14*u,w=o.w-28*u,a=76*u,b=(y,t,...r)=>o.botao(t,x,y*u,w,a,...r),d=(y,p,q)=>{o.botao(p[0],x,y*u,w/2-5*u,a,p[1],p[2]);o.botao(q[0],x+w/2+5*u,y*u,w/2-5*u,a,q[1],q[2])};
    b(20,'save_state','Salvar',atalho(m,'save_state'),0,1);b(106,'screenshot','Meus saves',atalho(m,'screenshot'));
    d(226,['volume_down','Vol −',atalho(m,'volume_down')],['volume_up','Vol +',atalho(m,'volume_up')]);b(312,'audio_mute','Mudo',atalho(m,'audio_mute'));b(432,'toggle_fast_forward','Acelerar',atalho(m,'toggle_fast_forward'));b(518,PAUSA,'Pausar',atalho(m,PAUSA));b(604,'menu_toggle','Menu',atalho(m,'menu_toggle'));
    b(724,'overlay_next',m?'Ver teclado':'Ver controle','',m?'t':'c');b(810,'overlay_next','Ocultar','','o');b(984,SAIR,'Sair',atalho(m,'exit_emulator'))})]}
 const larga=Math.min(180*u,modo==='lados'?lado:180*u);
 paginas.o=[folha('aba',modo==='ds'?W/2-90*u:0,0,larga,(modo==='ds'?34:44)*u,o=>{o.g.globalAlpha=.75;o.botao('overlay_next',4*u,2*u,o.w-8*u,o.h-6*u,modo==='ds'?'Mostrar barra':'Mostrar ajuda','',comControle?'c':'t')},true)];
 // avisos curtos, no canto do jogo ou no meio dele; o servidor só os mostra
 const CEL='0123456789',aviso={cw:R(21*u),ch:R(44*u),letras:CEL};
 folha('avisoletras',0,0,aviso.cw*CEL.length,aviso.ch,o=>{o.g.fillStyle=COR.cartao;o.g.fillRect(0,0,o.w,o.h);[...CEL].forEach((l,i)=>o.texto(l,(i+.5)*aviso.cw,aviso.ch/2,33,COR.texto,'center',600))});
 folha('avisosalvo',0,0,92*u,30*u,o=>{const g=o.g;o.caixa(0,0,o.w,o.h,'rgba(23,19,31,.82)',null,15);g.strokeStyle='#46d66e';g.lineWidth=2.4*u;g.lineCap=g.lineJoin='round';g.beginPath();g.moveTo(14*u,15.5*u);g.lineTo(18.5*u,20*u);g.lineTo(26.5*u,10.5*u);g.stroke();o.texto('Salvo',35*u,15*u,16,COR.texto,'left',500)},true);
 const tp=atalho(comControle,PAUSA)||nomeTecla(atalhos[PAUSA]||'');
 folha('avisopausa',0,0,620*u,150*u,o=>{o.texto('Jogo pausado',o.w/2,50*u,60,COR.texto,'center',700);o.texto('Clique em Pausar de novo para continuar'+(tp?` (${tp})`:''),o.w/2,112*u,24,COR.suave,'center',500)},true);
 // cartão do volume: o servidor completa com a barra cheia até o ponto certo e o número
 const VL=440*u,VA=78*u,bx=R(150*u),bl=R(200*u),ba=R(12*u);Object.assign(aviso,{vx:bx,vy:R((VA-ba)/2),vtx:R(VL-20*u),vty:R((VA-aviso.ch)/2)});
 folha('volumefundo',0,0,VL,VA,o=>{o.g.fillStyle=COR.cartao;o.g.fillRect(0,0,o.w,o.h);o.texto('Volume',24*u,VA/2,28,COR.texto,'left',600);o.g.fillStyle=COR.linha;o.g.fillRect(aviso.vx,aviso.vy,bl,ba)});
 folha('volumebarra',0,0,bl,ba,o=>{o.g.fillStyle=COR.foco;o.g.fillRect(0,0,o.w,o.h)});
 // a primeira página é a que aparece ao abrir; em telas largas o painel começa recolhido
 const ini=modo==='sobre'?'o':comControle?'c':'t',nomes=[ini,...['t','c','o'].filter(k=>k!==ini&&(modo!=='ds'||k==='o'))];
 const L=['overlays = '+nomes.length],N=v=>v.toFixed(6);
 nomes.forEach((nome,i)=>{const p='overlay'+i;let k=0;L.push(`${p}_name = "${nome}"`,`${p}_full_screen = true`,`${p}_normalized = true`,`${p}_range_mod = 1.0`,`${p}_alpha_mod = 1.0`);
  const add=(b,x,y,w,h)=>L.push(`${p}_desc${k} = "${b},${N(x/W)},${N(y/H)},rect,${N(w/W)},${N(h/H)}"`);
  for(const f of paginas[nome]){add('nul',f.x+f.w/2,f.y+f.h/2,f.w/2,f.h/2);L.push(`${p}_desc${k++}_overlay = "${f.img}"`)}
  for(const f of paginas[nome])for(const z of f.zonas){add(z.b,f.x+z.x,f.y+z.y,z.w,z.h);if(z.prox)L.push(`${p}_desc${k}_next_target = "${z.prox}"`);if(z.img)L.push(`${p}_desc${k}_overlay = "${z.img}"`,`${p}_desc${k}_alpha_mod = 0.0`);k++;
   if(z.b==='overlay_next'&&(z.prox==='o'||nome==='o')){add(ESCONDE,f.x+z.x,f.y+z.y,z.w,z.h);k++}}
  L.push(`${p}_descs = ${k}`)});
 const bs=paginas[nomes[0]].concat(paginas.t).flatMap(f=>f.zonas.filter(z=>z.b==='screenshot').map(z=>[R(f.x+z.x-z.w),R(f.y+z.y-z.h),R(f.y+z.y+z.h)]))[0]||[R(16*u),0,R(10*u)];
 const fl=paginas[ini].find(f=>f.zonas.some(z=>z.luz)),l=fl&&fl.zonas.find(z=>z.luz).luz;
 return{cfg:L.join('\n')+'\n',vp,imgs,modo,aviso,pad,sel:bs,luz:l?[R(fl.x+l[0]),R(fl.y+l[1]),R(l[2])]:[0,0,0],barra:modo==='ds'?R(H*ALTURA_BARRA):0}}
