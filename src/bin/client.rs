use tokio::io::{AsyncBufReadExt, AsyncWriteExt, BufReader};
use tokio::net::TcpStream;

#[tokio::main]
async fn main() -> Result<(), Box<dyn std::error::Error>> {
    let target = std::env::args()
        .nth(1)
        .unwrap_or_else(|| "127.0.0.1:8080".to_string());

    let stream = TcpStream::connect(&target).await?;
    println!("Connected to {} as {}", target, stream.local_addr()?);

    let (reader, mut writer) = stream.into_split();
    let recv_task = tokio::spawn(async move {
        let mut lines = BufReader::new(reader);
        let mut line = String::new();
        loop {
            line.clear();
            match lines.read_line(&mut line).await {
                Ok(0) => {
                    println!("Connection closed by server.");
                    break;
                }
                Ok(_) => print!("{}", line),
                Err(e) => {
                    eprintln!("Read error: {}", e);
                    break;
                }
            }
        }
    });

    let send_task = tokio::spawn(async move {
        let mut stdin = BufReader::new(tokio::io::stdin());
        let mut input = String::new();
        loop {
            input.clear();
            match stdin.read_line(&mut input).await {
                Ok(0) | Err(_) => break,
                Ok(_) => {
                    if writer.write_all(input.as_bytes()).await.is_err() {
                        break;
                    }
                }
            }
        }
    });

    tokio::select! {
        _ = recv_task => {}
        _ = send_task => {}
    }

    Ok(())
}
