import subprocess, sys
G = '/Users/n8/git/graph'; SHA = '4a66b7ce2'
name, a, b = sys.argv[1], int(sys.argv[2]), int(sys.argv[3])
t = subprocess.run(['git', '-C', G, 'show', f'{SHA}:docs/reviews/s324/{name}'], capture_output=True, text=True, errors='replace').stdout.split('\n')
for i in range(a, b + 1):
    print(f'{i}: {t[i-1][:int(sys.argv[4]) if len(sys.argv) > 4 else 900]}')
