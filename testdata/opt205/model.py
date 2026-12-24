from decimal import Decimal, ROUND_DOWN
def tmod(a,b): return a-b*(a//b) if b else a   # PL/I MOD: result nonneg
def tdiv(a,b):
    q=abs(a)//abs(b); return q if (a<0)==(b<0) else -q
print("== fmatrix")
n=24
A=[[i+j for j in range(1,n+1)] for i in range(1,n+1)]
B=[[i-j for j in range(1,n+1)] for i in range(1,n+1)]
C=[[sum(A[i][k]*B[k][j] for k in range(n)) for j in range(n)] for i in range(n)]
print(C[0][0],C[23][23],C[4][18],sum(C[i][i] for i in range(n)))
print(20*sum((i%7)*(i%5-2) for i in range(1,201)))
print("== sorting")
seed=4711;K=[];T=[]
for i in range(500):
    seed=(seed*1103+12345)%32749; K.append(seed); T.append(seed*7%10007)
K.sort();T.sort();c=0
for i in range(1,500): c=(c*3+K[i]+T[i])%99991
print(0,c,K[0],K[499],T[249])
print("== eightq")
def q(col,rows,up,dn):
    global found,tried
    for r in range(1,8):
        tried+=1
        if r not in rows and r-col not in up and r+col not in dn:
            if col==7: found+=1
            else: q(col+1,rows|{r},up|{r-col},dn|{r+col})
found=tried=0;q(1,frozenset(),frozenset(),frozenset());print(found,tried)
print("== stencil")
G=[[0]*34 for _ in range(34)];G[0]=[1000*j for j in range(34)]
for s in range(6):
    X=[r[:] for r in G]
    for i in range(1,33):
        for j in range(1,33): X[i][j]=tdiv(G[i-1][j]+G[i+1][j]+G[i][j-1]+G[i][j+1],4)
    G=X
print(sum(G[i][j] for i in range(1,33) for j in range(1,33)),G[1][1],G[6][20])
L=[[0]*34 for _ in range(34)]
for i in range(1,33):
    for j in range(1,33):
        if (i*5+j*j)%3==0:L[i][j]=1
for s in range(5):
    for i in range(1,33): L[i][0]=L[i][32];L[i][33]=L[i][1]
    for j in range(34): L[0][j]=L[32][j];L[33][j]=L[1][j]
    N=[r[:] for r in L];live=0
    for i in range(1,33):
        for j in range(1,33):
            k=sum(L[i+a][j+b] for a in(-1,0,1) for b in(-1,0,1) if a or b)
            N[i][j]=int(k==3 or (k==2 and L[i][j]==1));live+=N[i][j]
    L=N
print(live)
print("== hashtab")
heads=[[] for _ in range(31)];n=17;made=0
for i in range(1500):
    n=(n*57+91)%211
    w='SYM'+chr(65+n%26)+chr(48+n%10)+'   '
    p=0
    for ch in w:p=p*2+ord(ch)
    p%=31
    if w not in heads[p]: heads[p].append(w);made+=1
print(made,max(map(len,heads)),1500)
print("== tokens")
import re
t='alpha + 125*(beta - 37) / gamma_2 ** 4 - delta(9, 81) + omega'
names=sum(len(x) for x in re.findall(r'[a-z][a-z_0-9]*',t));nums=[int(x) for x in re.findall(r'(?<![a-z_0-9])[0-9]+',t)]
marks=len(re.sub(r'[a-z][a-z_0-9]*|[0-9]+| ','',t))
print(60*names,60*len(nums),60*marks,60*sum(nums))
print("== payrec")
D=Decimal;c2=lambda x:x.quantize(D('0.01'),ROUND_DOWN)
heads=[0]*7;money=[D(0)]*7
for w in range(12):
    for i in range(1,81):
        d=i%6+1;g='ABCD'[i%4];h=D(35+i%9);r=D('4.25')+i%5
        gross=c2(h*r)
        e={'A':D('25.50'),'B':D('12.25'),'C':c2(gross*D('0.05')),'D':D(0)}[g]
        if h>40:e=c2(e+(h-40)*r)
        gross+=e;heads[d]+=1;money[d]+=gross
for d in range(1,7):print(heads[d],money[d])
print("== reassoc")
TB=[0]+[3*i for i in range(1,65)]
S=T=U=V=0
for i in range(1,2001):
    x=i%50+1;y=1+x+2
    S+=16+x*8+4+7;T+=2*x*4+x;U+=TB[x+1]-TB[x]+(5-y-2)
    if x+3>20:V+=(y-1)+(y+1)
    else:V=V+(y+1)-(y-1)
    w=x*2-1
    if x%8==3:V+=w
    T=T-(y+10)+(y+10-x)
print(S,T,U,V)
print("== newton")
from fractions import Fraction as F
import math
print(sum(math.sqrt(i) for i in range(1,201))*1000)
print(float(sum(sum(F(j+1)*F(i,256)**j for j in range(8)) for i in range(1,301))*100))
print(float(sum(F(4)/(1+(F(2*i-1,2000))**2) for i in range(1,1001))/1000*100000))
print("== editing")
s=0
for i in range(1,151):
    line='Item%5d costs%11.2f.'%(i,i*3.25)
    s+=sum(ord(line[j]) for j in range(0,len(line),5))
print(s,line)
for i in range(1,13):print('%4d  %6d  %8d end'%(i,i*i,i**3))
