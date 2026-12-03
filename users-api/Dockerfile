FROM python:3.13-slim
WORKDIR /app
# Copio primero las dependencias para que Docker no reinstale todo cada vez que cambio el código
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
COPY main.py repositorio.py ./
EXPOSE 8000
# Con 0.0.0.0 la API escucha fuera del contenedor; con 127.0.0.1 no llegaría nada desde afuera
CMD ["uvicorn", "main:app", "--host", "0.0.0.0", "--port", "8000"]
