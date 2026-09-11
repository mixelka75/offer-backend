#!/usr/bin/env python3
"""Explicit live evaluation. Calls the normal API, including quotas and request ledger."""
import argparse,json,secrets,time,urllib.request,urllib.error,pathlib
p=argparse.ArgumentParser();p.add_argument('--url',default='http://127.0.0.1:8080');p.add_argument('--login',required=True);p.add_argument('--output',default='eval/results.json');args=p.parse_args()
import getpass
password=getpass.getpass('Пароль тестового аккаунта: ')
def call(path,body=None,token='',key=None):
 data=None if body is None else json.dumps(body,ensure_ascii=False).encode()
 req=urllib.request.Request(args.url+path,data=data,headers={'Content-Type':'application/json',**({'Authorization':'Bearer '+token} if token else {}),**({'Idempotency-Key':key} if key else {})})
 try:
  with urllib.request.urlopen(req,timeout=110) as r:return json.load(r)
 except urllib.error.HTTPError as e:raise RuntimeError(e.read().decode())
if not call('/health').get('aiConfigured'):raise SystemExit('OpenRouter не настроен: живые проверки не выполнены.')
auth=call('/v1/auth/login',dict(login=args.login,password=password));token=auth['token'];cases=json.loads(pathlib.Path(__file__).with_name('cases.json').read_text());results=[]
for case in cases:
 start=time.monotonic()
 try:
  state=call('/v1/state',token=token)
  state=call('/v1/commands/profile',{'revision':state['revision'],'profile':case['profile']},token)
  state=call('/v1/commands/resume',{'revision':state['revision'],'resume':{'title':'Проверка '+case['id'],'skills':case['profile']['skills'],'experience':case['profile']['experience'],'confirmed':True}},token)
  resume=state['resumes'][-1];before=call('/v1/usage',token=token)
  body={'revision':state['revision'],'jobId':case['jobId'],'resumeId':resume['id'],'resumeVersion':resume['version'],'response':''}
  if case['kind']=='discovery':body['text']='Опыта официальной работы нет. Готов учиться несколько недель, нужен понятный старт; хочу увидеть варианты сейчас.'
  response=call('/v1/ai/'+case['kind'],body,token,secrets.token_hex(16))
  after=call('/v1/usage',token=token)
  results.append({'id':case['id'],'status':'received','seconds':round(time.monotonic()-start,2),'costUsd':after['userSpent']-before['userSpent'],'result':response['result'],'review':{x:'NOT_REVIEWED' for x in case['assertions']}})
 except Exception as e:results.append({'id':case['id'],'status':'error','error':str(e),'seconds':round(time.monotonic()-start,2)})
 pathlib.Path(args.output).write_text(json.dumps(results,ensure_ascii=False,indent=2))
 print(case['id'],results[-1]['status'],flush=True)
print('Результаты записаны. Семантические критерии требуют ручной проверки; received не означает PASS.')
