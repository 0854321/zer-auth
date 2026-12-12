use std::io::Cursor;

use image::{ImageReader, Limits};

pub fn decode(data: &[u8]) -> Result<String, String> {
    if data.len() > 16 << 20 {
        return Err("图片过大，请选择小于 16 MB 的二维码图片".into());
    }
    let mut reader = ImageReader::new(Cursor::new(data))
        .with_guessed_format()
        .map_err(|_| "无法读取图片，请使用 PNG 或 JPEG 二维码图片")?;
    if !matches!(
        reader.format(),
        Some(image::ImageFormat::Png | image::ImageFormat::Jpeg)
    ) {
        return Err("无法读取图片，请使用 PNG 或 JPEG 二维码图片".into());
    }
    let mut limits = Limits::default();
    limits.max_image_width = Some(4096);
    limits.max_image_height = Some(4096);
    limits.max_alloc = Some(128 << 20);
    reader.limits(limits);
    let image = reader.decode().map_err(|_| "无法读取二维码图片")?;
    let mut prepared = rqrr::PreparedImage::prepare(image.into_luma8());
    let text = prepared
        .detect_grids()
        .into_iter()
        .find_map(|grid| grid.decode().ok())
        .map(|(_, text)| text)
        .ok_or("没有找到二维码，请选择完整清晰的二维码图片")?;
    crate::otp::parse_uri(&text)?;
    Ok(text)
}

#[cfg(test)]
mod tests {
    #[test]
    fn decodes_a_provisioning_qr_from_the_existing_import_flow() {
        use base64::{Engine, engine::general_purpose::STANDARD};
        let fixture: String =
            serde_json::from_str(include_str!("../tests/fixtures/provisioning.json")).unwrap();
        let data = STANDARD.decode(fixture).unwrap();
        assert_eq!(
            super::decode(&data).unwrap(),
            "otpauth://totp/GitHub:qr%40example.test?secret=JBSWY3DPEHPK3PXP&issuer=GitHub"
        );
        assert!(super::decode(b"not an image").is_err());
    }
}
